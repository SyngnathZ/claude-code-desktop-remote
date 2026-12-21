package admin

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ccdr/internal/config"
	"ccdr/internal/logfile"
)

func logFileStore(t *testing.T, home string, file *logfile.Writer) SettingsStore {
	t.Helper()
	rt := config.NewRuntime(&config.Config{IdleGateSeconds: 120})
	return NewSettingsStore(&config.Config{Home: home}, rt, &fakeNotifications{}, nil, func() []string { return nil }, nil, nil, nil, file)
}

func TestLogFileSwitchSavesAndApplies(t *testing.T) {
	home := t.TempDir()
	file := logfile.New(filepath.Join(home, "logs"))
	defer file.Close()
	store := logFileStore(t, home, file)
	on, off := true, false

	saved, err := store.Save(t.Context(), SettingsPatch{LogFile: &on})
	if err != nil || !saved.LogFile || !file.Enabled() || !strings.HasSuffix(saved.LogPath, filepath.Join("logs", "ccdr.log")) {
		t.Fatalf("on: %+v, %v, enabled %v", saved, err, file.Enabled())
	}
	t.Setenv("CCDR_HOME", home)
	if cfg, err := config.Load(); err != nil || !cfg.LogFile {
		raw, _ := os.ReadFile(config.SettingsPath(home))
		t.Fatalf("next start would not keep the switch on: %v, settings.json = %s", err, raw)
	}

	if saved, err = store.Save(t.Context(), SettingsPatch{LogFile: &off}); err != nil || saved.LogFile || file.Enabled() {
		t.Fatalf("off: %+v, %v", saved, err)
	}
}

func TestLogFileThatCannotOpenIsNotSavedAsOn(t *testing.T) {
	home := t.TempDir()
	blocker := filepath.Join(home, "blocker")
	os.WriteFile(blocker, nil, 0o600)
	file := logfile.New(filepath.Join(blocker, "logs"))
	store := logFileStore(t, home, file)
	on := true
	if _, err := store.Save(t.Context(), SettingsPatch{LogFile: &on}); err == nil {
		t.Fatal("saved on with a folder that cannot be made")
	}
	if file.Enabled() {
		t.Fatal("left on")
	}
	if raw, err := os.ReadFile(config.SettingsPath(home)); err == nil && strings.Contains(string(raw), "logFile") {
		t.Fatalf("settings.json = %s", raw)
	}
}
