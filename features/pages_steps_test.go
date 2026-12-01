package bubo_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/Brethel/bubo-memory/internal/db"
	"github.com/cucumber/godog"
)

// pagesState carries cross-step page handles (created ids) inside a scenario.
type pagesState struct {
	pageIDs map[string]string // name -> node id
}

func pagesStateFrom(ctx context.Context) *pagesState {
	if st, ok := ctx.Value(pagesStateKey{}).(*pagesState); ok && st != nil {
		return st
	}
	st := &pagesState{pageIDs: map[string]string{}}
	return st
}

type pagesStateKey struct{}

func ensurePagesBank(ctx context.Context, bankID string) (context.Context, error) {
	if _, err := hgStateFrom(ctx); err != nil {
		st, e := startHindsightDaemon(ctx)
		if e != nil {
			return ctx, e
		}
		ctx = context.WithValue(ctx, hgStateKey{}, st)
	}
	st, _ := hgStateFrom(ctx)
	if _, err := st.manager.GetBank(bankID); err != nil {
		if _, err := st.manager.CreateBank(bankID, bankID); err != nil {
			return ctx, err
		}
	}
	return ctx, nil
}

func givenABankExists(ctx context.Context, bankID string) (context.Context, error) {
	return ensurePagesBank(ctx, bankID)
}

func givenBankRetainsFact(ctx context.Context, bankID, factText string) (context.Context, error) {
	ctx, err := ensurePagesBank(ctx, bankID)
	if err != nil {
		return ctx, err
	}
	return ctx, hgDo(ctx, http.MethodPost, "/v1/default/banks/"+bankID+"/memories", fmt.Sprintf(`{"items":[{"content":%q}]}`, factText))
}

func whenClientCreatesFolder(ctx context.Context, name, bankID string) error {
	return hgDo(ctx, http.MethodPost, "/v1/default/banks/"+bankID+"/pages/folders", fmt.Sprintf(`{"name":%q}`, name))
}

func thenFolderResponseContainsID(ctx context.Context) error {
	st, err := hgStateFrom(ctx)
	if err != nil {
		return err
	}
	var resp struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal([]byte(st.lastBody), &resp); err != nil || resp.ID == "" {
		return fmt.Errorf("folder response missing id: %s", st.lastBody)
	}
	return nil
}

func whenClientCreatesPage(ctx context.Context, name, sourceQuery, bankID string) (context.Context, error) {
	ctx, err := ensurePagesBank(ctx, bankID)
	if err != nil {
		return ctx, err
	}
	if err := hgDo(ctx, http.MethodPost, "/v1/default/banks/"+bankID+"/pages", fmt.Sprintf(`{"name":%q,"source_query":%q}`, name, sourceQuery)); err != nil {
		return ctx, err
	}
	st, _ := hgStateFrom(ctx)
	pages := pagesStateFrom(ctx)
	ctx = context.WithValue(ctx, pagesStateKey{}, pages)
	if st.lastStatus == http.StatusOK {
		var resp struct {
			PageID string `json:"page_id"`
		}
		if err := json.Unmarshal([]byte(st.lastBody), &resp); err == nil && resp.PageID != "" {
			pages.pageIDs[name] = resp.PageID
		}
	}
	return ctx, nil
}

func thenPageCreateResponseComplete(ctx context.Context) error {
	st, err := hgStateFrom(ctx)
	if err != nil {
		return err
	}
	var resp struct {
		PageID        string `json:"page_id"`
		MentalModelID string `json:"mental_model_id"`
		OperationID   string `json:"operation_id"`
	}
	if err := json.Unmarshal([]byte(st.lastBody), &resp); err != nil {
		return err
	}
	if resp.PageID == "" || resp.MentalModelID == "" || resp.OperationID == "" {
		return fmt.Errorf("page create response incomplete: %s", st.lastBody)
	}
	return nil
}

func thenPageTreeContainsNamed(ctx context.Context, kind, name string) error {
	st, err := hgStateFrom(ctx)
	if err != nil {
		return err
	}
	if st.lastStatus != http.StatusOK {
		return fmt.Errorf("tree status = %d", st.lastStatus)
	}
	var resp struct {
		Roots []*db.PageNode `json:"roots"`
	}
	if err := json.Unmarshal([]byte(st.lastBody), &resp); err != nil {
		return err
	}
	var walk func(nodes []*db.PageNode) bool
	walk = func(nodes []*db.PageNode) bool {
		for _, n := range nodes {
			if n.Kind == kind && strings.EqualFold(n.Name, name) {
				return true
			}
			if walk(n.Children) {
				return true
			}
		}
		return false
	}
	if !walk(resp.Roots) {
		return fmt.Errorf("tree missing %s %q: %s", kind, name, st.lastBody)
	}
	return nil
}

func whenClientReadsPage(ctx context.Context, name, bankID string) error {
	pageID := pagesStateFrom(ctx).pageIDs[name]
	if pageID == "" {
		return fmt.Errorf("no created page named %q", name)
	}
	return hgDo(ctx, http.MethodGet, "/v1/default/banks/"+bankID+"/pages/"+pageID, "")
}

func thenPageBodyMentions(ctx context.Context, want string) error {
	st, err := hgStateFrom(ctx)
	if err != nil {
		return err
	}
	var doc struct {
		Name string `json:"name"`
		Body string `json:"body"`
	}
	if err := json.Unmarshal([]byte(st.lastBody), &doc); err != nil {
		return err
	}
	if !strings.Contains(doc.Body, want) {
		return fmt.Errorf("page body %q does not mention %q", doc.Body, want)
	}
	return nil
}

func whenClientSearchesPages(ctx context.Context, query, bankID string) error {
	return hgDo(ctx, http.MethodGet, "/v1/default/banks/"+bankID+"/pages/search?q="+query, "")
}

func thenPageSearchResultsContain(ctx context.Context, name string) error {
	st, err := hgStateFrom(ctx)
	if err != nil {
		return err
	}
	var resp struct {
		Results []struct {
			Name string `json:"name"`
		} `json:"results"`
	}
	if err := json.Unmarshal([]byte(st.lastBody), &resp); err != nil {
		return err
	}
	for _, hit := range resp.Results {
		if strings.EqualFold(hit.Name, name) {
			return nil
		}
	}
	return fmt.Errorf("search results missing %q: %s", name, st.lastBody)
}

func whenClientPatchesPageNode(ctx context.Context, name, bankID, newName string) (context.Context, error) {
	pageID := pagesStateFrom(ctx).pageIDs[name]
	if pageID == "" {
		return ctx, fmt.Errorf("no created page named %q", name)
	}
	pages := pagesStateFrom(ctx)
	ctx = context.WithValue(ctx, pagesStateKey{}, pages)
	err := hgDo(ctx, http.MethodPatch, "/v1/default/banks/"+bankID+"/pages/nodes/"+pageID, fmt.Sprintf(`{"name":%q}`, newName))
	if err == nil {
		st, _ := hgStateFrom(ctx)
		if st.lastStatus == http.StatusOK {
			pages.pageIDs[newName] = pageID
		}
	}
	return ctx, err
}

func whenClientPatchesPageNodeNoFields(ctx context.Context, nodeID, bankID string) (context.Context, error) {
	if _, err := hgStateFrom(ctx); err != nil {
		st, e := startHindsightDaemon(ctx)
		if e != nil {
			return ctx, e
		}
		ctx = context.WithValue(ctx, hgStateKey{}, st)
	}
	return ctx, hgDo(ctx, http.MethodPatch, "/v1/default/banks/"+bankID+"/pages/nodes/"+nodeID, `{}`)
}

func thenPageNameIs(ctx context.Context, name string) error {
	st, err := hgStateFrom(ctx)
	if err != nil {
		return err
	}
	var doc struct {
		Name string `json:"name"`
	}
	if err := json.Unmarshal([]byte(st.lastBody), &doc); err != nil {
		return err
	}
	if doc.Name != name {
		return fmt.Errorf("page name = %q, want %q", doc.Name, name)
	}
	return nil
}

func thenResponseStatusIs(ctx context.Context, want int) error {
	st, err := hgStateFrom(ctx)
	if err != nil {
		return err
	}
	if st.lastStatus != want {
		return fmt.Errorf("status = %d, want %d; body = %s", st.lastStatus, want, st.lastBody)
	}
	return nil
}

// registerPagesSteps binds the Hindsight pages-compatibility steps.
func registerPagesSteps(ctx *godog.ScenarioContext) {
	ctx.Step(`^a bank "([^"]+)" exists$`, givenABankExists)
	ctx.Step(`^the bank "([^"]+)" retains the fact "([^"]+)"$`, givenBankRetainsFact)
	ctx.Step(`^the client creates folder "([^"]+)" in bank "([^"]+)"$`, whenClientCreatesFolder)
	ctx.Step(`^the folder response must contain an id$`, thenFolderResponseContainsID)
	ctx.Step(`^the client creates page "([^"]+)" with source query "([^"]+)" in bank "([^"]+)"$`, whenClientCreatesPage)
	ctx.Step(`^the page create response must contain page_id mental_model_id and operation_id$`, thenPageCreateResponseComplete)
	ctx.Step(`^the page tree must contain a page named "([^"]+)"$`, func(c context.Context, n string) error { return thenPageTreeContainsNamed(c, "page", n) })
	ctx.Step(`^the page tree must contain a folder named "([^"]+)"$`, func(c context.Context, n string) error { return thenPageTreeContainsNamed(c, "folder", n) })
	ctx.Step(`^the client reads the page "([^"]+)" from bank "([^"]+)"$`, whenClientReadsPage)
	ctx.Step(`^the page body must mention "([^"]+)"$`, thenPageBodyMentions)
	ctx.Step(`^the client searches pages for "([^"]+)" in bank "([^"]+)"$`, whenClientSearchesPages)
	ctx.Step(`^the page search results must contain "([^"]+)"$`, thenPageSearchResultsContain)
	ctx.Step(`^the client patches the page node "([^"]+)" in bank "([^"]+)" with name "([^"]+)"$`, whenClientPatchesPageNode)
	ctx.Step(`^the client patches page node "([^"]+)" in bank "([^"]+)" with no fields$`, whenClientPatchesPageNodeNoFields)
	ctx.Step(`^the client patches page node "([^"]+)" in bank "([^"]+)" with name "([^"]+)"$`, whenClientPatchesPageNodeByID)
	ctx.Step(`^the page name must be "([^"]+)"$`, thenPageNameIs)
	ctx.Step(`^the response must be 409$`, func(c context.Context) error { return thenResponseStatusIs(c, 409) })
	ctx.Step(`^the response must be 400$`, func(c context.Context) error { return thenResponseStatusIs(c, 400) })
	ctx.Step(`^the response must be 404$`, func(c context.Context) error { return thenResponseStatusIs(c, 404) })
}

func whenClientPatchesPageNodeByID(ctx context.Context, nodeID, bankID, newName string) (context.Context, error) {
	if _, err := hgStateFrom(ctx); err != nil {
		st, e := startHindsightDaemon(ctx)
		if e != nil {
			return ctx, e
		}
		ctx = context.WithValue(ctx, hgStateKey{}, st)
	}
	return ctx, hgDo(ctx, http.MethodPatch, "/v1/default/banks/"+bankID+"/pages/nodes/"+nodeID, fmt.Sprintf(`{"name":%q}`, newName))
}
