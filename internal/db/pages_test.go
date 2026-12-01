package db

import (
	"errors"
	"strings"
	"testing"

	"github.com/Brethel/bubo-memory/internal/retain"
)

func TestPagesLifecycle(t *testing.T) {
	manager, err := NewManager(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer manager.Close()
	if _, err := manager.CreateBank("pg", "Pages"); err != nil {
		t.Fatal(err)
	}
	if err := manager.RetainFacts("pg", []retain.Fact{{ID: "f1", DocumentID: "d1", Text: "The API is deployed via Docker", FactType: "world"}}); err != nil {
		t.Fatal(err)
	}

	folder, err := manager.CreatePageFolder("pg", "Ops", "")
	if err != nil {
		t.Fatal(err)
	}
	if folder.Kind != "folder" || folder.Name != "Ops" || folder.ID == "" {
		t.Fatalf("folder = %+v", folder)
	}

	page, opID, err := manager.CreatePage("pg", "Deploying the API", "deployed Docker", folder.ID, nil)
	if err != nil {
		t.Fatal(err)
	}
	if opID == "" || page.MentalModelID == "" || page.Kind != "page" {
		t.Fatalf("page = %+v op = %q", page, opID)
	}
	doc, err := manager.GetPage("pg", page.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(doc.Body, "deployed via Docker") {
		t.Fatalf("page body does not synthesize from matching facts: %q", doc.Body)
	}
	if doc.Markdown == "" || !strings.Contains(doc.Markdown, "id:") || !strings.Contains(doc.Markdown, doc.Body) {
		t.Fatalf("page markdown missing frontmatter/body: %q", doc.Markdown)
	}

	// Case-insensitive duplicate name in the same folder → conflict.
	if _, _, err := manager.CreatePage("pg", "runbook-deploy", "deployed Docker", "", nil); err != nil {
		t.Fatalf("independent folder name should not conflict: %v", err)
	}
	_, _, err = manager.CreatePage("pg", "Deploying THE API", "deployed Docker", folder.ID, nil)
	if !errors.Is(err, ErrPageNameTaken) {
		t.Fatalf("duplicate page name err = %v, want ErrPageNameTaken", err)
	}

	tree, err := manager.GetPageTree("pg")
	if err != nil {
		t.Fatal(err)
	}
	var sawFolder, sawPage bool
	for _, root := range tree {
		if root.ID == folder.ID && root.Kind == "folder" {
			sawFolder = true
		}
		if root.ID == page.ID && root.Kind == "page" {
			sawPage = true
		}
		for _, child := range root.Children {
			if child.ID == page.ID {
				sawPage = true
			}
		}
	}
	if !sawFolder || !sawPage {
		t.Fatalf("tree = %+v, want folder %q and page %q", tree, folder.ID, page.ID)
	}

	got, err := manager.GetPage("pg", page.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "Deploying the API" || !strings.Contains(got.Body, "deployed via Docker") {
		t.Fatalf("got = %+v", got)
	}

	if _, err := manager.UpdatePageNode("pg", page.ID, ptr("Deploying the API v2"), nil, nil); err != nil {
		t.Fatal(err)
	}
	got, err = manager.GetPage("pg", page.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "Deploying the API v2" {
		t.Fatalf("name after patch = %q", got.Name)
	}

	hits, total, err := manager.SearchPages("pg", "deployed", 10)
	if err != nil {
		t.Fatal(err)
	}
	if total != 2 || len(hits) != 2 || hits[0].Snippet == "" {
		t.Fatalf("hits = %+v total = %d", hits, total)
	}
	foundPage := false
	for _, hit := range hits {
		if hit.ID == page.ID && hit.Name == "Deploying the API v2" {
			foundPage = true
		}
	}
	if !foundPage {
		t.Fatalf("search results missing renamed page: %+v", hits)
	}

	if _, err := manager.UpdatePageNode("pg", "kp_missing", ptr("Nope"), nil, nil); !errors.Is(err, ErrPageNotFound) {
		t.Fatalf("missing node err = %v, want ErrPageNotFound", err)
	}
	if _, err := manager.UpdatePageNode("pg", page.ID, nil, nil, nil); !errors.Is(err, ErrInvalidPagePatch) {
		t.Fatalf("empty patch err = %v, want ErrInvalidPagePatch", err)
	}
}

func ptr(s string) *string { return &s }
