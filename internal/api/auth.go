package api

import (
	"crypto/subtle"
	"net/http"
	"strings"
)

const bearerPrefix = "Bearer "

// apiTokenContextKey carries the configured token through handler options.
type handlerOptions struct {
	apiToken string
}

type handlerOption func(*handlerOptions)

// HandlerOption is the exported option type for wiring from cmd/bubo.
type HandlerOption = handlerOption

// WithAPIToken requires `Authorization: Bearer <token>` on every /v1 and /mcp
// request once configured. /health and /version stay unauthenticated so
// clients can probe lability before presenting credentials (GAPS #18).
func WithAPIToken(token string) handlerOption {
	return func(o *handlerOptions) { o.apiToken = strings.TrimSpace(token) }
}

// requireAPIToken rejects unauthenticated requests with the Hindsight JSON
// error shape. Comparison is constant-time so token length and prefix
// mismatches do not leak through response timing.
func requireAPIToken(token string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if token == "" {
			next.ServeHTTP(w, r)
			return
		}
		header := r.Header.Get("Authorization")
		if !strings.HasPrefix(header, bearerPrefix) || subtle.ConstantTimeCompare([]byte(strings.TrimPrefix(header, bearerPrefix)), []byte(token)) != 1 {
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("WWW-Authenticate", `Bearer realm="bubo"`)
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"detail":"Invalid or missing API token"}`))
			return
		}
		next.ServeHTTP(w, r)
	})
}
