package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Brethel/bubo-memory/internal/logger"
)

func TestParseConfigFlagsAndVerbosity(t *testing.T) {
	cfg, err := parseConfig([]string{"-vv", "-data-dir", "/tmp/data"})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.logLevel != logger.LevelTrace || cfg.dataDir != "/tmp/data" {
		t.Fatalf("cfg = %+v", cfg)
	}

	cfg, err = parseConfig([]string{"-v"})
	if err != nil || cfg.logLevel != logger.LevelDebug {
		t.Fatalf("cfg = %+v, err = %v", cfg, err)
	}

	if _, err := parseConfig([]string{"-log-level", "bogus"}); err == nil {
		t.Fatal("expected error for invalid -log-level")
	}

	mcpCfg, err := parseConfig([]string{"-mcp", "-mcp-bank", "project_alpha"})
	if err != nil || !mcpCfg.mcpMode || mcpCfg.mcpBank != "project_alpha" {
		t.Fatalf("mcpCfg = %+v, err = %v", mcpCfg, err)
	}
	tokCfg, err := parseConfig([]string{"-api-token", "sekret"})
	if err != nil || tokCfg.apiToken != "sekret" || tokCfg.mcpMode {
		t.Fatalf("tokCfg = %+v, err = %v", tokCfg, err)
	}
}

func TestRunPrintsVersionAndStartsServer(t *testing.T) {
	var out bytes.Buffer
	if err := run([]string{"-version"}, &out, nil); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), version) {
		t.Fatalf("version output = %q", out.String())
	}

	dir := t.TempDir()
	stop := make(chan struct{})
	close(stop)
	out.Reset()
	if err := run([]string{"-vv", "-data-dir", dir, "-addr", "127.0.0.1:0"}, &out, stop); err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(out.String(), `"msg":"bubo listening"`) {
		t.Fatalf("startup log = %q", out.String())
	}

	if err := run([]string{"-unknown-flag"}, &out, stop); err == nil {
		t.Fatal("expected error for unknown flag")
	}
	filePath := filepath.Join(dir, "not-a-dir")
	if err := os.WriteFile(filePath, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := run([]string{"-data-dir", filePath}, &out, stop); err == nil {
		t.Fatal("expected error when data-dir is a regular file")
	}
	if err := run([]string{"-data-dir", dir, "-listen", "http://bad"}, &out, stop); err == nil {
		t.Fatal("expected error for invalid listen scheme")
	}
	if err := run([]string{"-mcp", "-mcp-bank", "project_alpha", "-data-dir", dir}, &out, stop); err != nil {
		t.Fatalf("run(-mcp) with closed stop chan = %v", err)
	}
}
