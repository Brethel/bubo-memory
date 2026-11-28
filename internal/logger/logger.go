package logger

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
)

const (
	LevelInfo  = slog.LevelInfo
	LevelDebug = slog.LevelDebug
	LevelTrace = slog.Level(-8)
)

type contextKey struct{}

func ParseLevel(levelFlag string, verbose, veryVerbose bool) (slog.Level, error) {
	if veryVerbose {
		return LevelTrace, nil
	}
	if verbose {
		return LevelDebug, nil
	}
	switch strings.ToLower(strings.TrimSpace(levelFlag)) {
	case "", "info":
		return LevelInfo, nil
	case "debug":
		return LevelDebug, nil
	case "trace":
		return LevelTrace, nil
	default:
		return LevelInfo, fmt.Errorf("invalid log level %q", levelFlag)
	}
}

func WithLogger(ctx context.Context, log *slog.Logger) context.Context {
	return context.WithValue(ctx, contextKey{}, log)
}

func NewJSON(w io.Writer, level slog.Level) *slog.Logger {
	return slog.New(slog.NewJSONHandler(w, &slog.HandlerOptions{
		Level:       level,
		ReplaceAttr: redactAttr,
	}))
}

func RedactSecret(secret string) string {
	if len(secret) <= 8 {
		return "****"
	}
	return secret[:3] + "****" + secret[len(secret)-4:]
}

func redactAttr(_ []string, attr slog.Attr) slog.Attr {
	if attr.Key == slog.LevelKey {
		if lvl, ok := attr.Value.Any().(slog.Level); ok && lvl <= LevelTrace {
			return slog.String(slog.LevelKey, "TRACE")
		}
	}
	key := strings.ToLower(attr.Key)

	if !strings.Contains(key, "key") && !strings.Contains(key, "token") &&
		!strings.Contains(key, "authorization") && !strings.Contains(key, "password") {
		return attr
	}
	value := attr.Value.String()
	if strings.HasPrefix(value, "Bearer ") {
		value = "Bearer " + RedactSecret(strings.TrimPrefix(value, "Bearer "))
	} else {
		value = RedactSecret(value)
	}
	return slog.String(attr.Key, value)
}

func LoggerFromContext(ctx context.Context) *slog.Logger {
	if log, ok := ctx.Value(contextKey{}).(*slog.Logger); ok && log != nil {
		return log
	}
	return slog.Default()
}

func CorrelationMiddleware(log *slog.Logger) func(http.Handler) http.Handler {
	if log == nil {
		log = slog.Default()
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			correlationID := validCorrelationID(r.Header.Get("X-Correlation-ID"))
			w.Header().Set("X-Correlation-ID", correlationID)
			requestLog := log.With("correlation_id", correlationID)
			ctx := context.WithValue(r.Context(), contextKey{}, requestLog)
			started := time.Now()
			attrs := []any{"method", r.Method, "path", r.URL.Path}
			if key := r.Header.Get("X-LLM-Key"); key != "" {
				attrs = append(attrs, "llm_key", key)
			}
			requestLog.InfoContext(ctx, "request started", attrs...)

			writer := &statusWriter{ResponseWriter: w, status: http.StatusOK}
			next.ServeHTTP(writer, r.WithContext(ctx))
			requestLog.InfoContext(ctx, "request completed", "status", writer.status, "duration_ms", float64(time.Since(started).Microseconds())/1000)
		})
	}
}

func validCorrelationID(value string) string {
	parsed, err := uuid.Parse(value)
	if err == nil && parsed.Version() == 7 {
		return parsed.String()
	}
	return uuid.Must(uuid.NewV7()).String()
}

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(status int) {
	w.status = status
	w.ResponseWriter.WriteHeader(status)
}

func (w *statusWriter) Write(body []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	return w.ResponseWriter.Write(body)
}
