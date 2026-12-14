package main

import (
	"bytes"
	"errors"
	"flag"
	"testing"
)

func TestParseFlags(t *testing.T) {
	var errOut bytes.Buffer
	cfg, err := parseFlags(nil, &errOut)
	if err != nil {
		t.Fatalf("default parseFlags failed: %v", err)
	}
	if cfg.addr != "" || cfg.debug || cfg.logPath != "" || !cfg.stdio {
		t.Fatalf("unexpected default cfg: %+v", cfg)
	}

	cfg, err = parseFlags([]string{"--addr", ":2087", "--debug", "--log", "/tmp/lsp.log", "--stdio=false"}, &errOut)
	if err != nil {
		t.Fatalf("parseFlags with options failed: %v", err)
	}
	if cfg.addr != ":2087" || !cfg.debug || cfg.logPath != "/tmp/lsp.log" || cfg.stdio {
		t.Fatalf("unexpected parsed cfg: %+v", cfg)
	}

	errOut.Reset()
	if _, err := parseFlags([]string{"-h"}, &errOut); !errors.Is(err, flag.ErrHelp) {
		t.Fatalf("expected flag.ErrHelp, got %v", err)
	}

	errOut.Reset()
	if _, err := parseFlags([]string{"--nope"}, &errOut); err == nil {
		t.Fatal("expected error for unknown flag")
	}
}
