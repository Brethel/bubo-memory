package api

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/Brethel/bubo-memory/internal/db"
	"github.com/Brethel/bubo-memory/internal/llm"
	"github.com/Brethel/bubo-memory/internal/retain"
	"github.com/google/uuid"
)

const (
	maxRetainItems      = 100
	maxItemContentBytes = 1 << 20
	maxItemTags         = 32
)

var validTag = regexp.MustCompile(`^[a-zA-Z0-9_.:-]{1,64}$`)

type retainRequest struct {
	Items []struct {
		Content    string   `json:"content"`
		Context    string   `json:"context"`
		DocumentID string   `json:"document_id"`
		Timestamp  string   `json:"timestamp"`
		Tags       []string `json:"tags"`
		UpdateMode string   `json:"update_mode"`
	} `json:"items"`
	Async       bool   `json:"async"`
	OperationID string `json:"operation_id"`
}

func (h *Handler) retain(w http.ResponseWriter, r *http.Request) {
	var input retainRequest
	if err := decodeJSON(w, r, &input); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if len(input.Items) == 0 || len(input.Items) > maxRetainItems {
		writeError(w, http.StatusBadRequest, fmt.Errorf("items must contain between 1 and %d entries", maxRetainItems))
		return
	}
	if _, err := h.manager.GetBank(r.PathValue("bank_id")); err != nil {
		if !errors.Is(err, db.ErrBankNotFound) {
			writeBankError(w, err)
			return
		}
		// WHY: Hindsight mints the bank on first retain ("after the first retain
		// mints the bank"), so stock clients never PUT the bank first. Match that
		// contract; invalid IDs still 400 below.
		if _, err := h.manager.CreateBank(r.PathValue("bank_id"), r.PathValue("bank_id")); err != nil {
			writeBankError(w, err)
			return
		}
	}

	providerConfig, err := llm.FromHeaders(r.Header)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var facts []retain.Fact
	totalDropped := 0
	for _, item := range input.Items {
		content := strings.TrimSpace(item.Content)
		if content == "" || len(content) > maxItemContentBytes {
			writeError(w, http.StatusBadRequest, fmt.Errorf("item content must be between 1 and %d bytes", maxItemContentBytes))
			return
		}
		timestamp := strings.TrimSpace(item.Timestamp)
		if timestamp != "" {
			if _, err := time.Parse(time.RFC3339, timestamp); err != nil {
				writeError(w, http.StatusBadRequest, fmt.Errorf("invalid RFC3339 timestamp: %w", err))
				return
			}
		}
		if len(item.Tags) > maxItemTags {
			writeError(w, http.StatusBadRequest, fmt.Errorf("item tags cannot exceed %d entries", maxItemTags))
			return
		}
		for _, tag := range item.Tags {
			if !validTag.MatchString(tag) {
				writeError(w, http.StatusBadRequest, fmt.Errorf("invalid tag %q", tag))
				return
			}
		}
		explicitDocID := strings.TrimSpace(item.DocumentID)
		documentID := explicitDocID
		if documentID == "" {
			documentID = "doc_" + uuid.Must(uuid.NewV7()).String()
		}
		replaceDoc := explicitDocID != "" && !strings.EqualFold(strings.TrimSpace(item.UpdateMode), "append")

		var itemFacts []retain.Fact
		if providerConfig.BaseURL == "" {
			var dropped int
			itemFacts, dropped = retain.ExtractWithStats(documentID, content)
			totalDropped += dropped
		} else {
			completion, err := h.llm.Complete(r.Context(), providerConfig, content)
			if err != nil {
				writeLLMError(w, err)
				return
			}
			itemFacts, err = retain.ParseCompletion(documentID, completion)
			if err != nil {
				writeError(w, http.StatusBadGateway, err)
				return
			}
		}
		for i := range itemFacts {
			itemFacts[i].MentionedAt = timestamp
			itemFacts[i].Tags = item.Tags
			itemFacts[i].ReplaceDocument = replaceDoc
		}
		facts = append(facts, itemFacts...)
	}
	// WHY: Commit episodic facts and consolidated observations atomically in a
	// single SQLite write transaction so a consolidation failure never leaves
	// partial facts behind.
	operationID := strings.TrimSpace(input.OperationID)
	if input.Async && operationID == "" {
		operationID = uuid.Must(uuid.NewV7()).String()
	}
	fingerprint := fmt.Sprintf("%x", sha256.Sum256([]byte(strings.Join(func() []string {
		out := make([]string, 0, len(input.Items))
		for _, item := range input.Items {
			out = append(out, item.DocumentID+"\x00"+item.Content+"\x00"+item.UpdateMode)
		}
		return out
	}(), "\x00"))))
	if err := h.manager.RetainAndConsolidateIdempotent(r.Context(), r.PathValue("bank_id"), facts, nil, operationID, fingerprint); err != nil {
		if strings.Contains(err.Error(), "operation_id already used") {
			writeError(w, http.StatusConflict, err)
		} else {
			writeBankError(w, err)
		}
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"success":       true,
		"bank_id":       r.PathValue("bank_id"),
		"items_count":   len(input.Items),
		"facts_count":   len(facts),
		"dropped_count": totalDropped,
		"async":         input.Async,
		"operation_id":  operationID,
	})
}
