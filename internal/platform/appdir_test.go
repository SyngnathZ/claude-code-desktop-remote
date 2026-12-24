package platform

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestActiveClaudeAppDirPrefersNewestProfile(t *testing.T) {
	base := t.TempDir()
	official := filepath.Join(base, "Claude")
	thirdParty := filepath.Join(base, "Claude-3p")
	old := time.Now().Add(-48 * time.Hour)
	recent := time.Now().Add(-time.Hour)
	// Neither exists: the official profile stays the default.
	if got := activeClaudeAppDir([]string{official, thirdParty}); got != official {
		t.Fatalf("missing profiles: got %q, want %q", got, official)
	}
	for _, dir := range []string{official, thirdParty} {
		sessions := filepath.Join(dir, "claude-code-sessions")
		if err := os.MkdirAll(sessions, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	stamp := func(dir string, when time.Time) {
		t.Helper()
		versionDir := filepath.Join(dir, "claude-code", "2.1.355")
		if err := os.MkdirAll(versionDir, 0o700); err != nil {
			t.Fatal(err)
		}
		file := filepath.Join(versionDir, "session.json")
		if err := os.WriteFile(file, []byte("{}"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(file, when, when); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(versionDir, when, when); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(filepath.Join(dir, "claude-code"), when, when); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(dir, when, when); err != nil {
			t.Fatal(err)
		}
	}
	stamp(thirdParty, recent)
	stamp(official, old)
	if got := activeClaudeAppDir([]string{official, thirdParty}); got != thirdParty {
		t.Fatalf("third-party newest: got %q, want %q", got, thirdParty)
	}
	// Once official is active again, it wins.
	stamp(official, time.Now())
	if got := activeClaudeAppDir([]string{official, thirdParty}); got != official {
		t.Fatalf("official newest: got %q, want %q", got, official)
	}
	// Only the third-party profile exists.
	if err := os.RemoveAll(official); err != nil {
		t.Fatal(err)
	}
	if got := activeClaudeAppDir([]string{official, thirdParty}); got != thirdParty {
		t.Fatalf("official missing: got %q, want %q", got, thirdParty)
	}
}

func TestFileIdentityStableAcrossAppends(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "transcript.jsonl")
	if err := os.WriteFile(path, []byte("first\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	info1, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	id1 := FileIdentity(info1)
	if id1 == "" {
		t.Fatal("FileIdentity returned empty")
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString("second line\n"); err != nil {
		t.Fatal(err)
	}
	f.Close()
	info2, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if id2 := FileIdentity(info2); id2 != id1 {
		t.Fatalf("identity changed after append: %q -> %q", id1, id2)
	}
}
