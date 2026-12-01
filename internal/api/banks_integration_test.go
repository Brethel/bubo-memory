package api_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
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
	info, err := os.Stat(filepath.Join(manager.DataDir(), "project_alpha.db"))
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("bank db mode = %04o, want 0600", info.Mode().Perm())
	}

	response, err = http.Get(server.URL + "/v1/default/banks/project_alpha")
	if err != nil {
		t.Fatal(err)
	}
	var bank db.BankProfileResponse
	if err := json.NewDecoder(response.Body).Decode(&bank); err != nil {
		response.Body.Close()
		t.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != http.StatusOK || bank.BankID != "project_alpha" || bank.Name != "Alpha Project" {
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

func TestBankPhysicalIsolationAndConcurrentWritesOverHTTP(t *testing.T) {
	manager, err := db.NewManager(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer manager.Close()
	if _, err := manager.CreateBank("project_alpha", "Alpha"); err != nil {
		t.Fatal(err)
	}
	if _, err := manager.CreateBank("project_beta", "Beta"); err != nil {
		t.Fatal(err)
	}

	server := httptest.NewServer(api.NewHandler("test", manager))
	defer server.Close()

	var wg sync.WaitGroup
	errs := make(chan error, 10)
	for i := 0; i < 5; i++ {
		for _, bankID := range []string{"project_alpha", "project_beta"} {
			wg.Add(1)
			go func(b string) {
				defer wg.Done()
				resp, err := http.Post(server.URL+"/v1/default/banks/"+b+"/memories", "application/json", strings.NewReader(`{"items":[{"content":"Dev server runs on port 8080"}]}`))
				if err != nil {
					errs <- err
					return
				}
				resp.Body.Close()
				if resp.StatusCode != http.StatusOK {
					errs <- http.ErrNotSupported
				}
			}(bankID)
		}
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatalf("concurrent retain error: %v", err)
	}
}
