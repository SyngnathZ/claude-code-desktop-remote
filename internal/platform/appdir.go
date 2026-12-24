package platform

import (
	"os"
	"path/filepath"
	"time"
)

// activeClaudeAppDir chooses the Claude Desktop user-data directory to read.
// Official account sign-in stores state under the first candidate (…/Claude)
// while third-party inference mode (CC Switch, "Configure Third-Party
// Inference") runs Claude Desktop with a separate profile directory
// (…/Claude-3p). Both can exist on one machine, so pick the one whose
// claude-code state was written most recently; a candidate that does not exist
// never wins over one that does. Callers can still override the result with
// CCDR_CLAUDE_APP_DIR.
func activeClaudeAppDir(candidates []string) string {
	best, newest := "", time.Time{}
	fallback := ""
	for _, candidate := range candidates {
		if candidate == "" {
			continue
		}
		if fallback == "" {
			fallback = candidate
		}
		when, ok := claudeAppDirTime(candidate)
		if ok && (best == "" || when.After(newest)) {
			best, newest = candidate, when
		}
	}
	if best != "" {
		return best
	}
	return fallback
}

// claudeAppDirTime reports the latest write time of a Claude profile that
// contains any state, or false when the profile directory does not exist.
func claudeAppDirTime(dir string) (time.Time, bool) {
	info, err := os.Stat(dir)
	if err != nil || !info.IsDir() {
		return time.Time{}, false
	}
	newest := info.ModTime()
	if when := newestModTime(filepath.Join(dir, "claude-code"), 2); when.After(newest) {
		newest = when
	}
	if when := newestModTime(filepath.Join(dir, "claude-code-sessions"), 2); when.After(newest) {
		newest = when
	}
	return newest, true
}

// newestModTime returns the latest modification time of dir or its children
// down to depth levels.
func newestModTime(dir string, depth int) time.Time {
	info, err := os.Stat(dir)
	if err != nil {
		return time.Time{}
	}
	newest := info.ModTime()
	if depth <= 0 || !info.IsDir() {
		return newest
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return newest
	}
	for _, entry := range entries {
		if entry.IsDir() {
			if when := newestModTime(filepath.Join(dir, entry.Name()), depth-1); when.After(newest) {
				newest = when
			}
			continue
		}
		if info, err := entry.Info(); err == nil && info.ModTime().After(newest) {
			newest = info.ModTime()
		}
	}
	return newest
}
