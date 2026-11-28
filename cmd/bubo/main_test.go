package main

import (
	"bytes"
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
}
