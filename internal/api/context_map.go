package api

import (
	"net/http"

	"github.com/Brethel/bubo-memory/internal/db"
)

func (h *Handler) getContextMap(w http.ResponseWriter, r *http.Request) {
	if _, err := h.manager.GetBank(r.PathValue("bank_id")); err != nil {
		writeBankError(w, err)
		return
	}
	mappings, err := h.manager.ListContextMappings(r.PathValue("bank_id"))
	if err != nil {
		writeBankError(w, err)
		return
	}
	if mappings == nil {
		mappings = []db.ContextMapping{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"mappings": mappings})
}

func (h *Handler) putContextMap(w http.ResponseWriter, r *http.Request) {
	if _, err := h.manager.GetBank(r.PathValue("bank_id")); err != nil {
		writeBankError(w, err)
		return
	}
	var mapping db.ContextMapping
	if err := decodeJSON(w, r, &mapping); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	stored, err := h.manager.PutContextMapping(r.PathValue("bank_id"), mapping)
	if err != nil {
		writeBankError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, stored)
}
