package api

import (
	"fmt"
	"net/http"
	"strings"

	"github.com/Brethel/bubo-memory/internal/retain"
	"github.com/google/uuid"
)

type retainRequest struct {
	Items []struct {
		Content    string   `json:"content"`
		Context    string   `json:"context"`
		DocumentID string   `json:"document_id"`
		Timestamp  string   `json:"timestamp"`
		Tags       []string `json:"tags"`
	} `json:"items"`
	Async bool `json:"async"`
}

func (h *Handler) retain(w http.ResponseWriter, r *http.Request) {
	var input retainRequest
	if err := decodeJSON(w, r, &input); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if len(input.Items) == 0 || len(input.Items) > 100 {
		writeError(w, http.StatusBadRequest, fmt.Errorf("items must contain between 1 and 100 entries"))
		return
	}
	if _, err := h.manager.GetBank(r.PathValue("bank_id")); err != nil {
		writeBankError(w, err)
		return
	}

	var facts []retain.Fact
	for _, item := range input.Items {
		content := strings.TrimSpace(item.Content)
		if content == "" || len(content) > 1<<20 {
			writeError(w, http.StatusBadRequest, fmt.Errorf("item content must be between 1 and 1048576 bytes"))
			return
		}
		documentID := item.DocumentID
		if documentID == "" {
			documentID = "doc_" + uuid.NewString()
		}
		facts = append(facts, retain.Extract(documentID, content)...)
	}
	if err := h.manager.RetainFacts(r.PathValue("bank_id"), facts); err != nil {
		writeBankError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"success":     true,
		"bank_id":     r.PathValue("bank_id"),
		"items_count": len(input.Items),
		"async":       input.Async,
	})
}
