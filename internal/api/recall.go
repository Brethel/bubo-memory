package api

import (
	"net/http"

	"github.com/Brethel/bubo-memory/internal/db"
)

func (h *Handler) recall(w http.ResponseWriter, r *http.Request) {
	bankID := r.PathValue("bank_id")
	if _, err := h.manager.GetBank(bankID); err != nil {
		writeBankError(w, err)
		return
	}
	var req db.RecallQuery
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	results, err := h.manager.Recall(bankID, req)
	if err != nil {
		writeBankError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"results": results})
}
