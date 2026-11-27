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

func TestBankLifecycleOverHTTP(t *testing.T) {
	manager, err := db.NewManager(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer manager.Close()

	server := httptest.NewServer(api.NewHandler("test", manager))
	defer server.Close()

	request, err := http.NewRequest(http.MethodPut, server.URL+"/v1/default/banks/project_alpha", strings.NewReader(`{"name":"Alpha Project"}`))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/json")
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Fatalf("create status = %d, want 200", response.StatusCode)
	}

	response, err = http.Get(server.URL + "/v1/default/banks/project_alpha")
	if err != nil {
		t.Fatal(err)
	}
	var bank db.Bank
	if err := json.NewDecoder(response.Body).Decode(&bank); err != nil {
		response.Body.Close()
		t.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != http.StatusOK || bank.ID != "project_alpha" || bank.Name != "Alpha Project" {
		t.Fatalf("get response = status %d, bank %+v", response.StatusCode, bank)
	}

	request, err = http.NewRequest(http.MethodDelete, server.URL+"/v1/default/banks/project_alpha", nil)
	if err != nil {
		t.Fatal(err)
	}
	response, err = http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Fatalf("delete status = %d, want 200", response.StatusCode)
	}

	response, err = http.Get(server.URL + "/v1/default/banks/project_alpha")
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != http.StatusNotFound {
		t.Fatalf("missing bank status = %d, want 404", response.StatusCode)
	}
}
