package api_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Brethel/bubo-memory/internal/api"
	"github.com/Brethel/bubo-memory/internal/db"
)

func TestRetainFactsOverHTTP(t *testing.T) {
	manager, err := db.NewManager(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer manager.Close()
	if _, err := manager.CreateBank("dev_bank", "Dev"); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(api.NewHandler("test", manager))
	defer server.Close()

	body := `{"items":[{"content":"I spoke with Bob today. We decided to rewrite the memory engine in Go because Python was too slow."}]}`
	request, err := http.NewRequest(http.MethodPost, server.URL+"/v1/default/banks/dev_bank/memories", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/json")
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", response.StatusCode)
	}
	var result struct {
		Success    bool `json:"success"`
		ItemsCount int  `json:"items_count"`
	}
	if err := json.NewDecoder(response.Body).Decode(&result); err != nil {
		t.Fatal(err)
	}
	if !result.Success || result.ItemsCount != 1 {
		t.Fatalf("response = %+v", result)
	}

	database, err := manager.Open("dev_bank")
	if err != nil {
		t.Fatal(err)
	}
	var facts, observations int
	if err := database.QueryRow("SELECT COUNT(*) FROM facts").Scan(&facts); err != nil {
		t.Fatal(err)
	}
	if err := database.QueryRow("SELECT COUNT(*) FROM observations").Scan(&observations); err != nil {
		t.Fatal(err)
	}
	if facts != 3 || observations == 0 {
		t.Fatalf("facts = %d, observations = %d, want 3 facts and >0 observations", facts, observations)
	}

	badTimestamp := `{"items":[{"content":"Valid content","timestamp":"not-a-timestamp"}]}`
	badResp, err := http.Post(server.URL+"/v1/default/banks/dev_bank/memories", "application/json", strings.NewReader(badTimestamp))
	if err != nil {
		t.Fatal(err)
	}
	badResp.Body.Close()
	if badResp.StatusCode != http.StatusBadRequest {
		t.Fatalf("bad timestamp status = %d, want 400", badResp.StatusCode)
	}
}
