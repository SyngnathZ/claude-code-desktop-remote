package admin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"ccdr/internal/config"
	"ccdr/internal/httpapi"
	"ccdr/internal/platform"
)

// ErrInvalidSettings means a patch holds a value the admin page may not save.
var ErrInvalidSettings = errors.New("invalid settings")
var errCLICommandUnavailable = errors.New("configured Claude Code command is unavailable")
var errCLICommandLocked = errors.New("Claude Code command is set by CCDR_CLAUDE_COMMAND")

const (
	maxIdleGateSeconds  = 3600
	maxInstructionsRune = 2000
)

var validEfforts = map[string]bool{"": true, "low": true, "medium": true, "high": true, "xhigh": true, "max": true}

// Settings are the live settings the admin page shows.
type Settings struct {
	SettingsPath       string                       `json:"settingsPath"`
	PublicURL          string                       `json:"publicUrl"`
	IdleGateSeconds    int                          `json:"idleGateSeconds"`
	Notifications      httpapi.NotificationSettings `json:"notifications"`
	NewSession         config.NewSessionDefaults    `json:"newSession"`
	Models             []string                     `json:"models"`
	CLI                config.CLISettings           `json:"cli"`
	CLICommandLocked   bool                         `json:"cliCommandLocked"`
	CLIResumeOffReason string                       `json:"cliResumeOffReason,omitempty"`
	LogFile            bool                         `json:"logFile"`
	LogPath            string                       `json:"logPath,omitempty"`
}

// NotificationPatch changes only the switches that are present.
type NotificationPatch struct {
	Enabled  *bool `json:"enabled"`
	Awaiting *bool `json:"awaiting"`
	Done     *bool `json:"done"`
}

// SettingsPatch changes only the groups that are present; newSession is replaced whole.
type SettingsPatch struct {
	PublicURL       *string                    `json:"publicUrl"`
	IdleGateSeconds *int                       `json:"idleGateSeconds"`
	Notifications   *NotificationPatch         `json:"notifications"`
	NewSession      *config.NewSessionDefaults `json:"newSession"`
	CLI             *config.CLIPatch           `json:"cli"`
	LogFile         *bool                      `json:"logFile"`
}

type SettingsStore interface {
	Get() Settings
	Save(context.Context, SettingsPatch) (Settings, error)
}

// LogFile is the switch that keeps ccdr's log on disk.
type LogFile interface {
	Enabled() bool
	SetEnabled(on bool) error
	Path() string
}

// NotificationStore is the push service's global switches.
type NotificationStore interface {
	NotificationSettings() httpapi.NotificationSettings
	UpdateNotifications(enabled, awaiting, done *bool) (httpapi.NotificationSettings, error)
}

type settingsStore struct {
	home               string
	runtime            *config.Runtime
	push               NotificationStore
	resolves           func(model string) bool
	models             func() []string
	applyPublic        func(publicURL string) // tells pairing links, the host check and push about a new public URL
	cliCommandLocked   bool
	probeCLI           func(context.Context, string) (string, error)
	cliResumeOffReason func() string
	logFile            LogFile
}

// NewSettingsStore writes settings.json first and changes the live value only after the file is saved.
func NewSettingsStore(cfg *config.Config, runtime *config.Runtime, push NotificationStore, resolves func(string) bool, models func() []string, applyPublic func(string), probeCLI func(context.Context, string) (string, error), cliResumeOffReason func() string, logFile LogFile) SettingsStore {
	return &settingsStore{home: cfg.Home, runtime: runtime, push: push, resolves: resolves, models: models, applyPublic: applyPublic,
		cliCommandLocked: cfg.CLICommandLocked, probeCLI: probeCLI, cliResumeOffReason: cliResumeOffReason, logFile: logFile}
}

func (s *settingsStore) Get() Settings {
	models := s.models()
	if models == nil {
		models = []string{}
	}
	offReason := ""
	if s.cliResumeOffReason != nil {
		offReason = s.cliResumeOffReason()
	}
	logOn, logPath := false, ""
	if s.logFile != nil {
		logOn, logPath = s.logFile.Enabled(), displayPath(s.logFile.Path())
	}
	return Settings{
		LogFile:            logOn,
		LogPath:            logPath,
		CLIResumeOffReason: offReason,
		SettingsPath:       displaySettingsPath(s.home),
		PublicURL:          s.runtime.PublicURL(),
		IdleGateSeconds:    s.runtime.IdleGateSeconds(),
		Notifications:      s.push.NotificationSettings(),
		NewSession:         s.runtime.NewSession(),
		Models:             models,
		CLI:                s.runtime.CLI(),
		CLICommandLocked:   s.cliCommandLocked,
	}
}

func displaySettingsPath(dataDir string) string { return displayPath(config.SettingsPath(dataDir)) }

// displayPath writes a path under the home folder from ~.
func displayPath(path string) string {
	if abs, err := filepath.Abs(path); err == nil {
		path = abs
	}
	if home := platform.HomeDir(); filepath.IsAbs(home) {
		if rel, err := filepath.Rel(home, path); err == nil && filepath.IsLocal(rel) {
			return filepath.Join("~", rel)
		}
	}
	return path
}

func (s *settingsStore) Save(ctx context.Context, p SettingsPatch) (Settings, error) {
	if p.IdleGateSeconds != nil && (*p.IdleGateSeconds < 0 || *p.IdleGateSeconds > maxIdleGateSeconds) {
		return Settings{}, ErrInvalidSettings
	}
	var publicURL *string
	if p.PublicURL != nil {
		normalized, err := config.NormalizePublicURL(*p.PublicURL)
		if err != nil {
			return Settings{}, ErrInvalidSettings
		}
		publicURL = &normalized
	}
	if n := p.NewSession; n != nil {
		n.Model = strings.TrimSpace(n.Model)
		n.Effort = strings.ToLower(strings.TrimSpace(n.Effort))
		n.Instructions = strings.TrimSpace(n.Instructions)
		if !validEfforts[n.Effort] || utf8.RuneCountInString(n.Instructions) > maxInstructionsRune ||
			(n.Model != "" && !s.resolves(n.Model)) {
			return Settings{}, ErrInvalidSettings
		}
	}

	if patch := p.CLI; patch != nil {
		if patch.AutoContinue != nil && s.cliResumeOffReason != nil && s.cliResumeOffReason() != "" {
			return Settings{}, ErrInvalidSettings
		}
		if patch.IdleMinutes != nil && !config.ValidCLIIdleMinutes(*patch.IdleMinutes) {
			return Settings{}, ErrInvalidSettings
		}
		if patch.Command != nil {
			if s.cliCommandLocked {
				return Settings{}, errCLICommandLocked
			}
			command := strings.TrimSpace(*patch.Command)
			if command == "" || strings.ContainsRune(command, 0) {
				return Settings{}, errCLICommandUnavailable
			}
			if _, err := checkCLIVersion(ctx, s.probeCLI, command); err != nil {
				return Settings{}, errCLICommandUnavailable
			}
			patch.Command = &command
		}
	}

	file := map[string]any{}
	if p.IdleGateSeconds != nil {
		file["idleGateSeconds"] = *p.IdleGateSeconds
	}
	if p.NewSession != nil {
		file["newSession"] = *p.NewSession
	}
	if p.LogFile != nil {
		if s.logFile == nil {
			return Settings{}, ErrInvalidSettings
		}
		file["logFile"] = *p.LogFile
	}
	if err := ctx.Err(); err != nil {
		return Settings{}, err
	}
	// The file opens before the setting is saved, so a folder that cannot be written is never saved as on.
	logWasOn := s.logFile != nil && s.logFile.Enabled()
	if p.LogFile != nil && *p.LogFile {
		if err := s.logFile.SetEnabled(true); err != nil {
			return Settings{}, fmt.Errorf("open log file: %w", err)
		}
	}
	if err := s.runtime.SaveAdminSettings(s.home, file, publicURL, p.CLI); err != nil {
		if p.LogFile != nil {
			_ = s.logFile.SetEnabled(logWasOn)
		}
		return Settings{}, err
	}
	if p.LogFile != nil && !*p.LogFile {
		_ = s.logFile.SetEnabled(false)
	}
	if p.IdleGateSeconds != nil {
		s.runtime.SetIdleGateSeconds(*p.IdleGateSeconds)
	}
	if p.NewSession != nil {
		s.runtime.SetNewSession(*p.NewSession)
	}
	if publicURL != nil {
		s.runtime.SetPublicURL(*publicURL)
		if s.applyPublic != nil {
			s.applyPublic(*publicURL)
		}
	}
	if n := p.Notifications; n != nil {
		if _, err := s.push.UpdateNotifications(n.Enabled, n.Awaiting, n.Done); err != nil {
			return s.Get(), err
		}
	}
	return s.Get(), nil
}

func saveSettings(w http.ResponseWriter, r *http.Request, store SettingsStore) {
	var patch SettingsPatch
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&patch); err != nil || decoder.Decode(new(any)) != io.EOF {
		adminError(w, http.StatusBadRequest, "INVALID_SETTINGS")
		return
	}
	saved, err := store.Save(r.Context(), patch)
	switch {
	case errors.Is(err, errCLICommandUnavailable):
		adminError(w, http.StatusBadRequest, "CLI_COMMAND_UNAVAILABLE")
	case errors.Is(err, errCLICommandLocked):
		adminError(w, http.StatusConflict, "CLI_COMMAND_LOCKED")
	case errors.Is(err, ErrInvalidSettings):
		adminError(w, http.StatusBadRequest, "INVALID_SETTINGS")
	case err != nil:
		log.Printf("save settings: %v", err)
		adminError(w, http.StatusInternalServerError, "SETTINGS_NOT_SAVED")
	default:
		writeSettings(w, saved)
	}
}

func writeSettings(w http.ResponseWriter, s Settings) {
	writeJSON(w, struct {
		OK bool `json:"ok"`
		Settings
	}{true, s})
}
