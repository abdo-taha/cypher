package main

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRun(t *testing.T) {
	for _, tc := range []struct {
		name    string
		args    []string
		want    string
		wantErr bool
	}{
		{"no arguments", nil, "cypher", false},
		{"help", []string{"--help"}, "watch", false},
		{"version", []string{"--version"}, "Cypher 0.0.1-dev\n", false},
		{"watch help", []string{"watch", "--help"}, "--config PATH", false},
		{"missing path", []string{"watch", "--config"}, "", true},
		{"empty path", []string{"watch", "--config="}, "", true},
		{"unknown flag", []string{"watch", "--unknown"}, "", true},
		{"extra version argument", []string{"--version", "extra"}, "", true},
		{"unknown command", []string{"start"}, "", true},
		{"extra arguments", []string{"watch", "extra"}, "", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out, diagnostics bytes.Buffer
			err := run(tc.args, &out, &diagnostics)
			if (err != nil) != tc.wantErr || !strings.Contains(out.String(), tc.want) || diagnostics.Len() != 0 {
				t.Fatalf("stdout=%q stderr=%q err=%v", out.String(), diagnostics.String(), err)
			}
		})
	}
}

func TestWatchConfigPath(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	path := filepath.Join(dir, "custom settings.yaml")
	if err := os.WriteFile(path, []byte(settings), 0600); err != nil {
		t.Fatal(err)
	}
	err := run([]string{"watch", "--config", path}, io.Discard, io.Discard)
	if err == nil || !strings.Contains(err.Error(), "missing from PATH") {
		t.Fatalf("expected startup to reach GitHub CLI validation, got %v", err)
	}
}
