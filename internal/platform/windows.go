//go:build windows

package platform

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"os/user"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

type windowsPlatform struct {
	writeFile func(*os.File, []byte) (int, error)
}

// Current returns the platform implementation for this build.
func Current() Platform {
	return windowsPlatform{writeFile: (*os.File).Write}
}

// ShutdownContext is canceled when the OS asks the server to stop.
func ShutdownContext() (context.Context, context.CancelFunc) {
	return signal.NotifyContext(context.Background(), os.Interrupt)
}

// Restart starts the same executable with the same arguments and environment
// after this process exits. The replacement tolerates the brief window where
// the old process still holds the listening sockets (see listenWithRetry).
func Restart() error {
	executable, err := os.Executable()
	if err != nil {
		return err
	}
	cmd := exec.Command(executable, os.Args[1:]...)
	cmd.Env = append(os.Environ(), "CCDR_RESTART_CHILD=1")
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	if err := cmd.Start(); err != nil {
		return err
	}
	os.Exit(0)
	return nil
}

func (windowsPlatform) DataDir() string {
	return homePath(".ccdr")
}

// ClaudeAppDir returns the Electron user-data directory of the installed
// Claude Desktop. Official accounts use %APPDATA%\Claude; third-party
// inference mode (CC Switch and Configure Third-Party Inference) runs the app
// with --user-data-dir=%LOCALAPPDATA%\Claude-3p. When both exist, the one
// written to most recently wins.
func (windowsPlatform) ClaudeAppDir() string {
	candidates := []string{roamingPath("Claude"), localPath("Claude-3p")}
	best, newest := "", time.Time{}
	for _, candidate := range candidates {
		if candidate == "" {
			continue
		}
		when := newestModTime(filepath.Join(candidate, "claude-code"), 2)
		if when.After(newest) {
			best, newest = candidate, when
		}
	}
	if best != "" {
		return best
	}
	return candidates[0]
}

func (windowsPlatform) ClaudeConfigDir() string {
	return homePath(".claude")
}

func localPath(parts ...string) string {
	base := os.Getenv("LOCALAPPDATA")
	if base == "" {
		base = homePath("AppData", "Local")
	}
	if base == "" {
		return ""
	}
	return filepath.Join(append([]string{base}, parts...)...)
}

func roamingPath(parts ...string) string {
	base := os.Getenv("APPDATA")
	if base == "" {
		base = homePath("AppData", "Roaming")
	}
	if base == "" {
		return ""
	}
	return filepath.Join(append([]string{base}, parts...)...)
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

func homePath(parts ...string) string {
	home := HomeDir()
	if home == "" {
		return ""
	}
	return filepath.Join(append([]string{home}, parts...)...)
}

// HomeDir returns the user's profile directory.
func HomeDir() string {
	home, err := os.UserHomeDir()
	if err != nil {
		account, err := user.Current()
		if err != nil || account.HomeDir == "" {
			return ""
		}
		home = account.HomeDir
	}
	return home
}

func (windowsPlatform) Command(ctx context.Context, name string, args ...string) *exec.Cmd {
	// gh has no native -C option. Translate the platform repository scope
	// to a process working directory before starting the native command.
	if name == "gh" && len(args) >= 2 && args[0] == "-C" {
		cmd := exec.CommandContext(ctx, name, args[2:]...)
		cmd.Dir = args[1]
		return cmd
	}
	return exec.CommandContext(ctx, name, args...)
}

var windowsReservedNames = map[string]bool{
	"CON": true, "PRN": true, "AUX": true, "NUL": true,
	"COM1": true, "COM2": true, "COM3": true, "COM4": true, "COM5": true, "COM6": true, "COM7": true, "COM8": true, "COM9": true,
	"LPT1": true, "LPT2": true, "LPT3": true, "LPT4": true, "LPT5": true, "LPT6": true, "LPT7": true, "LPT8": true, "LPT9": true,
}

func (windowsPlatform) ValidName(name string) bool {
	if name == "" || name == "." || name == ".." || strings.ContainsAny(name, `<>:"/\|?*`) {
		return false
	}
	for _, r := range name {
		if r < 0x20 {
			return false
		}
	}
	if strings.HasSuffix(name, " ") || strings.HasSuffix(name, ".") {
		return false
	}
	base, _, _ := strings.Cut(name, ".")
	if windowsReservedNames[strings.ToUpper(base)] {
		return false
	}
	return true
}

func (p windowsPlatform) SafeWrite(path string, data []byte) error {
	// Windows has no directory fsync and os.Rename replaces an existing file.
	return safeWriteFile(path, data, p.writeFile, func(*os.File) error { return nil })
}

func (windowsPlatform) OpenWithin(root, name string) (*os.File, error) {
	return OpenWithin(root, name)
}

var (
	kernel32                          = syscall.NewLazyDLL("kernel32.dll")
	user32                            = syscall.NewLazyDLL("user32.dll")
	procGetFinalPathNameByHandle     = kernel32.NewProc("GetFinalPathNameByHandleW")
	procGetTickCount                 = kernel32.NewProc("GetTickCount")
	procGetTickCount64               = kernel32.NewProc("GetTickCount64")
	procGetLastInputInfo             = user32.NewProc("GetLastInputInfo")
	procTerminateProcess             = kernel32.NewProc("TerminateProcess")
)

// FilePath returns the final path of an already opened file.
func FilePath(file *os.File) (string, error) {
	conn, err := file.SyscallConn()
	if err != nil {
		return "", err
	}
	var path string
	var callErr error
	controlErr := conn.Control(func(fd uintptr) {
		buf := make([]uint16, 512)
		for {
			n, _, errno := procGetFinalPathNameByHandle.Call(fd, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)), 0)
			if n == 0 {
				if errno != nil {
					callErr = errno
				} else {
					callErr = syscall.EINVAL
				}
				return
			}
			if int(n) < len(buf) {
				path = syscall.UTF16ToString(buf[:n])
				return
			}
			buf = make([]uint16, n+1)
		}
	})
	if controlErr != nil {
		return "", controlErr
	}
	if callErr != nil {
		return "", callErr
	}
	return cleanFinalPath(path), nil
}

func cleanFinalPath(path string) string {
	if rest, ok := strings.CutPrefix(path, `\\?\UNC\`); ok {
		return `\\` + rest
	}
	return strings.TrimPrefix(path, `\\?\`)
}

// FileIdentity identifies a file across CCDR restarts and atomic replacement
// by its creation time, last write time and size.
func FileIdentity(info os.FileInfo) string {
	stat, ok := info.Sys().(*syscall.Win32FileAttributeData)
	if !ok {
		return ""
	}
	created := uint64(stat.CreationTime.HighDateTime)<<32 | uint64(stat.CreationTime.LowDateTime)
	written := uint64(stat.LastWriteTime.HighDateTime)<<32 | uint64(stat.LastWriteTime.LowDateTime)
	size := uint64(stat.FileSizeHigh)<<32 | uint64(stat.FileSizeLow)
	return fmt.Sprintf("%x:%x:%x", created, written, size)
}

func sentFilePath(path string) string { return path }

// OpenSentFile pins an authorized path and rejects redirection through a link.
func OpenSentFile(path string) (*os.File, error) {
	cleaned := filepath.Clean(path)
	if !filepath.IsAbs(cleaned) {
		return nil, ErrOutsideRoot
	}
	file, err := OpenWithin(filepath.Dir(cleaned), filepath.Base(cleaned))
	if err != nil {
		return nil, err
	}
	actual, err := FilePath(file)
	if err != nil {
		file.Close()
		return nil, err
	}
	if !strings.EqualFold(actual, cleaned) {
		file.Close()
		return nil, ErrOutsideRoot
	}
	return file, nil
}

const (
	openRootFlags     = os.O_RDONLY
	OpenNoFollowFlags = 0
	nullDevice        = "NUL"
	falseCommand      = "cmd.exe /d /c exit 1"
)

type lastInputInfo struct {
	cbSize uint32
	dwTime uint32
}

// IdleFor returns how long the user has been away from keyboard and mouse.
func (windowsPlatform) IdleFor() (time.Duration, error) {
	var info lastInputInfo
	info.cbSize = uint32(unsafe.Sizeof(info))
	if r, _, err := procGetLastInputInfo.Call(uintptr(unsafe.Pointer(&info))); r == 0 {
		return 0, fmt.Errorf("GetLastInputInfo: %w", err)
	}
	now, _, _ := procGetTickCount64.Call()
	if now == 0 {
		now, _, _ = procGetTickCount.Call()
	}
	idleMillis := uint64(now) - uint64(info.dwTime)
	if now < 1<<32 && uint32(now) < info.dwTime {
		// 32-bit tick counter wrapped between the two calls.
		idleMillis = uint64(uint32(now) - info.dwTime)
	}
	return time.Duration(idleMillis) * time.Millisecond, nil
}

// SingleLink reports whether the file has a single hard link. Windows file
// attributes do not expose the link count, so the check is skipped there.
func SingleLink(info os.FileInfo) bool { return true }

const (
	processQueryLimitedInformation = 0x1000
	stillActive                    = 259
)

func ProcessExists(pid int) bool {
	if pid <= 0 {
		return false
	}
	const processQueryLimitedInformation = 0x1000
	handle, err := syscall.OpenProcess(processQueryLimitedInformation, false, uint32(pid))
	if err != nil {
		// Access denied means the process exists but belongs to someone else.
		return errors.Is(err, syscall.ERROR_ACCESS_DENIED)
	}
	defer syscall.CloseHandle(handle)
	var code uint32
	if err := syscall.GetExitCodeProcess(handle, &code); err != nil {
		return true
	}
	return code == stillActive
}

// SetupProcessGroup keeps child console processes from receiving this
// process's Ctrl+C; Windows has no POSIX process groups to create.
func SetupProcessGroup(cmd *exec.Cmd) {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.CreationFlags |= syscall.CREATE_NEW_PROCESS_GROUP
}

// KillProcessGroup ends the process and its descendants with taskkill.
func KillProcessGroup(cmd *exec.Cmd) error {
	if cmd.Process == nil {
		return os.ErrProcessDone
	}
	kill := exec.Command("taskkill", "/PID", strconv.Itoa(cmd.Process.Pid), "/T", "/F")
	kill.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	_ = kill.Run()
	if err := cmd.Process.Kill(); err != nil && !errors.Is(err, os.ErrProcessDone) {
		return err
	}
	return nil
}

func IsNotDir(err error) bool { return false }
