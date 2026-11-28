package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"

	"github.com/Brethel/bubo-memory/internal/db"
	"github.com/Brethel/bubo-memory/internal/llm"
	"github.com/Brethel/bubo-memory/internal/logger"
)

const maxRequestBodyBytes = 1 << 20

type Handler struct {
	manager *db.Manager
	llm     *llm.Client
}

func NewHandler(version string, manager *db.Manager, logs ...*slog.Logger) http.Handler {
	h := &Handler{manager: manager, llm: llm.NewClient(nil)}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", health(version))
	mux.HandleFunc("PUT /v1/default/banks/{bank_id}", h.putBank)
	mux.HandleFunc("GET /v1/default/banks/{bank_id}", h.getBank)
	mux.HandleFunc("DELETE /v1/default/banks/{bank_id}", h.deleteBank)
	mux.HandleFunc("POST /v1/default/banks/{bank_id}/memories", h.retain)
	mux.HandleFunc("POST /v1/default/banks/{bank_id}/memories/recall", h.recall)
	mux.HandleFunc("POST /v1/default/banks/{bank_id}/reflect", h.reflect)
	mux.HandleFunc("GET /v1/default/banks/{bank_id}/context-map", h.getContextMap)

	mux.HandleFunc("PUT /v1/default/banks/{bank_id}/context-map", h.putContextMap)
	log := slog.Default()
	if len(logs) > 0 && logs[0] != nil {
		log = logs[0]
	}
	return logger.CorrelationMiddleware(log)(mux)
}

func health(version string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "version": version})
	}
}

func (h *Handler) putBank(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Name string `json:"name"`
	}
	if err := decodeJSON(w, r, &input); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	bank, err := h.manager.CreateBank(r.PathValue("bank_id"), input.Name)
	if err != nil {
		writeBankError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, bank)
}

func (h *Handler) getBank(w http.ResponseWriter, r *http.Request) {
	bank, err := h.manager.GetBank(r.PathValue("bank_id"))
	if err != nil {
		writeBankError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, bank)
}

func (h *Handler) deleteBank(w http.ResponseWriter, r *http.Request) {
	if err := h.manager.DeleteBank(r.PathValue("bank_id")); err != nil {
		writeBankError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"success": true})
}

func decodeJSON(w http.ResponseWriter, r *http.Request, target any) error {
	if r.Body == nil {
		return errors.New("request body is required")
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxRequestBodyBytes))

	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return fmt.Errorf("invalid JSON body: %w", err)
	}
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		if err == nil {
			return errors.New("request body must contain one JSON object")
		}
		return fmt.Errorf("invalid trailing JSON: %w", err)
	}
	return nil
}

func writeBankError(w http.ResponseWriter, err error) {
	status := http.StatusInternalServerError
	switch {
	case errors.Is(err, db.ErrInvalidBankID), errors.Is(err, db.ErrInvalidBankName), errors.Is(err, db.ErrInvalidContextMap), errors.Is(err, db.ErrInvalidRecallQuery), errors.Is(err, db.ErrInvalidReflectRequest):
		status = http.StatusBadRequest
	case errors.Is(err, db.ErrBankNotFound):
		status = http.StatusNotFound
	}
	writeError(w, status, err)
}

// WHY: Centralize upstream LLM status propagation (e.g. HTTP 401 token expiry)
// so retain and reflect handlers do not duplicate the UpstreamError check.
func writeLLMError(w http.ResponseWriter, err error) {
	var upstream *llm.UpstreamError
	if errors.As(err, &upstream) {
		writeError(w, upstream.StatusCode, upstream)
		return
	}
	writeError(w, http.StatusBadGateway, err)
}

func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
