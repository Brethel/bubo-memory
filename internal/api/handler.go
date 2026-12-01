package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"github.com/Brethel/bubo-memory/internal/db"
	"github.com/Brethel/bubo-memory/internal/llm"
	"github.com/Brethel/bubo-memory/internal/logger"
	"github.com/Brethel/bubo-memory/internal/mcpserver"
)

const maxRequestBodyBytes = 1 << 20

type Handler struct {
	manager *db.Manager
	llm     *llm.Client
	version string
}

// WHY: Split Hindsight v1 protocol routes onto /v1/ and expose the scoped MCP
// Streamable HTTP handler on /mcp under the same correlation/redaction middleware.
func NewHandler(version string, manager *db.Manager, logs ...*slog.Logger) http.Handler {
	return NewHandlerWithOptions(version, manager, nil, logs...)
}

// NewHandlerWithOptions builds the HTTP surface with optional configuration
// such as an API token, keeping NewHandler backward compatible.
func NewHandlerWithOptions(version string, manager *db.Manager, opts []handlerOption, logs ...*slog.Logger) http.Handler {
	h := &Handler{manager: manager, llm: llm.NewClient(nil), version: version}
	o := handlerOptions{}
	for _, opt := range opts {
		opt(&o)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", health(version))
	mux.HandleFunc("GET /version", h.getVersion)
	protected := http.NewServeMux()
	protected.Handle("/v1/", h.v1Handler())
	protected.Handle("/mcp", mcpserver.NewHTTPHandler(version, manager, mcpserver.Options{}))
	mux.Handle("/v1", requireAPIToken(o.apiToken, protected))
	mux.Handle("/v1/", requireAPIToken(o.apiToken, protected))
	mux.Handle("/mcp", requireAPIToken(o.apiToken, protected))

	log := slog.Default()
	if len(logs) > 0 && logs[0] != nil {
		log = logs[0]
	}
	return logger.CorrelationMiddleware(log)(mux)
}

func (h *Handler) v1Handler() http.Handler {
	v1 := http.NewServeMux()
	v1.HandleFunc("PUT /v1/default/banks/{bank_id}", h.putBank)
	v1.HandleFunc("PATCH /v1/default/banks/{bank_id}", h.putBank)
	v1.HandleFunc("GET /v1/default/banks", h.listBanks)
	v1.HandleFunc("GET /v1/default/banks/{bank_id}/documents", h.listDocuments)
	v1.HandleFunc("POST /v1/default/banks/{bank_id}/pages", h.createPage)
	v1.HandleFunc("POST /v1/default/banks/{bank_id}/pages/folders", h.createPageFolder)
	v1.HandleFunc("GET /v1/default/banks/{bank_id}/pages/tree", h.pageTree)
	v1.HandleFunc("GET /v1/default/banks/{bank_id}/pages/search", h.searchPages)
	v1.HandleFunc("GET /v1/default/banks/{bank_id}/pages/{page_id}", h.getPage)
	v1.HandleFunc("PATCH /v1/default/banks/{bank_id}/pages/nodes/{node_id}", h.patchPageNode)
	v1.HandleFunc("GET /v1/default/banks/{bank_id}", h.getBank)
	v1.HandleFunc("DELETE /v1/default/banks/{bank_id}", h.deleteBank)
	v1.HandleFunc("POST /v1/default/banks/{bank_id}/memories", h.retain)
	v1.HandleFunc("POST /v1/default/banks/{bank_id}/memories/recall", h.recall)
	v1.HandleFunc("POST /v1/default/banks/{bank_id}/reflect", h.reflect)
	v1.HandleFunc("GET /v1/default/banks/{bank_id}/context-map", h.getContextMap)
	v1.HandleFunc("PUT /v1/default/banks/{bank_id}/context-map", h.putContextMap)
	v1.HandleFunc("GET /v1/version", h.getVersion)
	// WHY: The Hindsight client's isEndpointMissing latches only on the JSON
	// body {"detail":"Not Found"}; a text/plain 404 is retried forever.
	v1.HandleFunc("/v1/", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"detail":"Not Found"}`))
	})
	return v1
}

func (h *Handler) getVersion(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"version": h.version})
}

func health(version string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "version": version})
	}
}

func (h *Handler) putBank(w http.ResponseWriter, r *http.Request) {
	bank, err := h.upsertBankProfile(w, r)
	if err != nil {
		return
	}
	writeJSON(w, http.StatusOK, bank.Profile())
}

// WHY: PUT creates with defaults; PATCH updates only supplied fields. Both
// return the Hindsight BankProfileResponse shape (GAPS #15).
func (h *Handler) upsertBankProfile(w http.ResponseWriter, r *http.Request) (db.Bank, error) {
	var input struct {
		Name        *string `json:"name"`
		Mission     *string `json:"mission"`
		Disposition *string `json:"disposition"`
	}
	if err := decodeBankJSON(w, r, &input); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return db.Bank{}, err
	}
	bankID := r.PathValue("bank_id")
	if r.Method == http.MethodPatch {
		existing, err := h.manager.GetBank(bankID)
		if err != nil {
			writeBankError(w, err)
			return db.Bank{}, err
		}
		name := existing.Name
		if input.Name != nil {
			name = strings.TrimSpace(*input.Name)
		}
		mission := existing.Mission
		if input.Mission != nil {
			mission = *input.Mission
		}
		disposition := existing.Disposition
		if input.Disposition != nil {
			disposition = *input.Disposition
		}
		bank, err := h.manager.UpsertBank(bankID, name, mission, disposition)
		if err != nil {
			writeBankError(w, err)
			return db.Bank{}, err
		}
		return bank, nil
	}
	name := bankID
	if input.Name != nil {
		name = strings.TrimSpace(*input.Name)
	}
	mission, disposition := "", ""
	if input.Mission != nil {
		mission = *input.Mission
	}
	if input.Disposition != nil {
		disposition = *input.Disposition
	}
	bank, err := h.manager.UpsertBank(bankID, name, mission, disposition)
	if err != nil {
		writeBankError(w, err)
		return db.Bank{}, err
	}
	return bank, nil
}

func (h *Handler) listDocuments(w http.ResponseWriter, r *http.Request) {
	limit, offset := 100, 0
	if v := r.URL.Query().Get("limit"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 && n <= 1000 {
			limit = n
		}
	}
	if v := r.URL.Query().Get("offset"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= 0 {
			offset = n
		}
	}
	tags := r.URL.Query()["tags"]
	if len(tags) == 1 {
		tags = strings.Split(tags[0], ",")
	}
	items, total, err := h.manager.ListDocuments(r.PathValue("bank_id"), limit, offset, r.URL.Query().Get("q"), tags, r.URL.Query().Get("tags_match"))
	if err != nil {
		writeBankError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "total": total})
}

func (h *Handler) listBanks(w http.ResponseWriter, _ *http.Request) {
	banks, err := h.manager.ListBanks()
	if err != nil {
		writeBankError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, banks)
}

func (h *Handler) getBank(w http.ResponseWriter, r *http.Request) {
	bank, err := h.manager.GetBank(r.PathValue("bank_id"))
	if err != nil {
		writeBankError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, bank.Profile())
}

func (h *Handler) deleteBank(w http.ResponseWriter, r *http.Request) {
	if err := h.manager.DeleteBank(r.PathValue("bank_id")); err != nil {
		writeBankError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"success": true})
}

func decodeBankJSON(w http.ResponseWriter, r *http.Request, target any) error {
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
		return errors.New("request body must contain one JSON object")
	}
	return nil
}

func decodeJSON(w http.ResponseWriter, r *http.Request, target any) error {
	if r.Body == nil {
		return errors.New("request body is required")
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxRequestBodyBytes))

	// WHY: The Hindsight reference server ignores unknown fields (its models set
	// no additionalProperties), and stock clients send strategy/operation_id/
	// max_tokens on every call. Strict decoding here 400s every core request.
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

// WHY: Hindsight is FastAPI-based, so every error body is {"detail": ...};
// typed Hindsight SDKs read `detail` and the coding-agent client keys off it
// for feature detection (GAPS #16). A legacy {"error"} key breaks both.
func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"detail": err.Error()})
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
