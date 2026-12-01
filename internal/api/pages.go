package api

import (
	"net/http"
	"strconv"

	"github.com/Brethel/bubo-memory/internal/db"
)

// Pages endpoints mirror the Hindsight knowledge surface (GAPS #12). All
// shapes and error semantics follow the reference API: 409 on duplicate page
// names, 400 on empty PATCH bodies, 404 on unknown nodes and banks.

func (h *Handler) createPageFolder(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Name     string `json:"name"`
		ParentID string `json:"parent_id"`
	}
	if err := decodeJSON(w, r, &input); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	folder, err := h.manager.CreatePageFolder(r.PathValue("bank_id"), input.Name, input.ParentID)
	writePageResult(w, folder, err)
}

func (h *Handler) createPage(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Name        string   `json:"name"`
		SourceQuery string   `json:"source_query"`
		ParentID    string   `json:"parent_id"`
		Tags        []string `json:"tags"`
	}
	if err := decodeJSON(w, r, &input); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	node, operationID, err := h.manager.CreatePage(r.PathValue("bank_id"), input.Name, input.SourceQuery, input.ParentID, input.Tags)
	if err != nil {
		writePageResult(w, node, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"page_id":         node.ID,
		"mental_model_id": node.MentalModelID,
		"operation_id":    operationID,
	})
}

func (h *Handler) pageTree(w http.ResponseWriter, r *http.Request) {
	roots, err := h.manager.GetPageTree(r.PathValue("bank_id"))
	if err != nil {
		writeBankError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"roots": roots})
}

func (h *Handler) getPage(w http.ResponseWriter, r *http.Request) {
	doc, err := h.manager.GetPage(r.PathValue("bank_id"), r.PathValue("page_id"))
	if err != nil {
		writeBankError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, doc)
}

func (h *Handler) patchPageNode(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Name     *string  `json:"name"`
		ParentID *string  `json:"parent_id"`
		Tags     []string `json:"tags"`
	}
	if err := decodeJSON(w, r, &input); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	// Hindsight rejects an empty PATCH body with 400 (GAPS #12 evidence).
	if input.Name == nil && input.ParentID == nil && input.Tags == nil {
		writeError(w, http.StatusBadRequest, db.ErrInvalidPagePatch)
		return
	}
	node, err := h.manager.UpdatePageNode(r.PathValue("bank_id"), r.PathValue("node_id"), input.Name, input.ParentID, input.Tags)
	writePageResult(w, node, err)
}

func (h *Handler) searchPages(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query().Get("q")
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	hits, total, err := h.manager.SearchPages(r.PathValue("bank_id"), query, limit)
	if err != nil {
		writeBankError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"results": hits, "total": total})
}

// writePageResult maps page-domain errors onto the Hindsight status codes.
func writePageResult(w http.ResponseWriter, node db.PageNode, err error) {
	if err == nil {
		writeJSON(w, http.StatusOK, node)
		return
	}
	switch {
	case isConflict(err):
		writeError(w, http.StatusConflict, err)
	case errorsIsPageNotFound(err):
		writeError(w, http.StatusNotFound, err)
	case errorsIsPageInvalid(err):
		writeError(w, http.StatusBadRequest, err)
	default:
		writeBankError(w, err)
	}
}

func isConflict(err error) bool { return err == db.ErrPageNameTaken }

func errorsIsPageNotFound(err error) bool {
	return err == db.ErrPageNotFound
}

func errorsIsPageInvalid(err error) bool {
	return err == db.ErrInvalidPagePatch || err == db.ErrInvalidPageName || err == db.ErrInvalidRecallQuery
}
