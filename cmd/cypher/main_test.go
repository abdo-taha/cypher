package main

import (
	"bytes"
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
