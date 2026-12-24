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
