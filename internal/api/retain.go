package api

import (
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/Brethel/bubo-memory/internal/llm"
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

	providerConfig, err := llm.FromHeaders(r.Header)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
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
		if providerConfig.BaseURL == "" {
			facts = append(facts, retain.Extract(documentID, content)...)
			continue
		}
		completion, err := h.llm.Complete(r.Context(), providerConfig, content)
		if err != nil {
			var upstream *llm.UpstreamError
			if errors.As(err, &upstream) {
				writeError(w, upstream.StatusCode, upstream)
			} else {
				writeError(w, http.StatusBadGateway, err)
			}
			return
		}
		extracted, err := retain.ParseCompletion(documentID, completion)
		if err != nil {
			writeError(w, http.StatusBadGateway, err)
			return
		}
		facts = append(facts, extracted...)
	}
	if err := h.manager.RetainFacts(r.PathValue("bank_id"), facts); err != nil {
		writeBankError(w, err)
		return
	}
	if err := h.manager.ConsolidateFactsWithTriage(r.Context(), r.PathValue("bank_id"), facts, nil); err != nil {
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
