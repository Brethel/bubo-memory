package api

import (
	"errors"
	"net/http"
	"strings"

	"github.com/Brethel/bubo-memory/internal/db"
	"github.com/Brethel/bubo-memory/internal/llm"
)

func (h *Handler) reflect(w http.ResponseWriter, r *http.Request) {
	bankID := r.PathValue("bank_id")
	if _, err := h.manager.GetBank(bankID); err != nil {
		writeBankError(w, err)
		return
	}
	var req db.ReflectRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	providerConfig, err := llm.FromHeaders(r.Header)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	resp, prompt, err := h.manager.Reflect(bankID, req)
	if err != nil {
		writeBankError(w, err)
		return
	}
	if providerConfig.BaseURL != "" && len(resp.BasedOn) > 0 {
		completion, err := h.llm.Complete(r.Context(), providerConfig, prompt)
		if err != nil {
			var upstream *llm.UpstreamError
			if errors.As(err, &upstream) {
				writeError(w, upstream.StatusCode, upstream)
			} else {
				writeError(w, http.StatusBadGateway, err)
			}
			return
		}
		if trimmed := strings.TrimSpace(completion); trimmed != "" {
			resp.Text = trimmed
		}
	}
	writeJSON(w, http.StatusOK, resp)
}
