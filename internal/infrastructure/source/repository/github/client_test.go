package github

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/abdo-taha/cypher/internal/apperr"
	"github.com/abdo-taha/cypher/internal/apperr/apperrcodes"
	"github.com/abdo-taha/cypher/internal/domain/repository"
)

func TestResolveRejectsInvalidIdentity(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fixture uses a POSIX shell")
	}
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	if err := os.WriteFile(filepath.Join(dir, "gh"), []byte("#!/bin/sh\necho \"$REPLY\"\n"), 0700); err != nil {
		t.Fatal(err)
	}
	c, err := NewClient("org/code")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, reply string
		code        apperrcodes.Code
	}{
		{"redirect", `{"full_name":"org/other","id":1}`, apperrcodes.InvalidConfiguration},
		{"missing ID", `{"full_name":"org/code"}`, apperrcodes.InvalidResponse},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("REPLY", tc.reply)
			ref, err := c.Resolve(context.Background())
			var failure *apperr.Error
			if ref != (repository.Ref{}) || !errors.As(err, &failure) || failure.Code != tc.code {
				t.Fatalf("ref=%v err=%v", ref, err)
			}
		})
	}
}
