//go:build windows

package platform

import (
	"errors"
	"os"
	"os/exec"
	"strconv"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

type processInfo struct {
	parent, group int
	started       uint64
	dead          bool
}

// ProcessSnapshot can be shared by all session trees for one poll.
type ProcessSnapshot struct {
	at        time.Time
	processes map[int]processInfo
	children  map[int][]int
}

func SnapshotProcesses() (ProcessSnapshot, error) {
	snapshot := ProcessSnapshot{at: time.Now()}
	processes, err := readProcesses()
	if err != nil {
		return snapshot, err
	}
	snapshot.processes, snapshot.children = processes, make(map[int][]int)
	for pid, info := range processes {
		snapshot.children[info.parent] = append(snapshot.children[info.parent], pid)
	}
	return snapshot, nil
}

// Running reports whether the snapshot shows a live process.
func (s ProcessSnapshot) Running(pid int) bool {
	info, found := s.processes[pid]
	return found && !info.dead
}

func readProcesses() (map[int]processInfo, error) {
	const (
		th32csSnapProcess  = 0x00000002
		processQueryLimited = 0x1000
	)
	handle, err := syscall.CreateToolhelp32Snapshot(th32csSnapProcess, 0)
	if err != nil {
		return nil, err
	}
	defer syscall.CloseHandle(handle)
	var entry syscall.ProcessEntry32
	entry.Size = uint32(unsafe.Sizeof(entry))
	if err := syscall.Process32First(handle, &entry); err != nil {
		return nil, err
	}
	processes := make(map[int]processInfo, 256)
	for {
		if entry.ProcessID != 0 {
			processes[int(entry.ProcessID)] = processInfo{
				parent: int(entry.ParentProcessID),
				started: processStartTime(entry.ProcessID, processQueryLimited),
			}
		}
		if err := syscall.Process32Next(handle, &entry); err != nil {
			break
		}
	}
	return processes, nil
}

func processStartTime(pid uint32, access uint32) uint64 {
	handle, err := syscall.OpenProcess(access, false, pid)
	if err != nil {
		return 0
	}
	defer syscall.CloseHandle(handle)
	var creation, exit, kernel, user syscall.Filetime
	if err := syscall.GetProcessTimes(handle, &creation, &exit, &kernel, &user); err != nil {
		return 0
	}
	return uint64(creation.HighDateTime)<<32 | uint64(creation.LowDateTime)
}

// ProcessTree remembers descendants of a started child.
type ProcessTree struct {
	mu       sync.Mutex
	root     *os.Process
	lastScan time.Time
	known    map[int]processInfo
}

func NewProcessTree(root *os.Process) *ProcessTree {
	return &ProcessTree{root: root}
}

func (t *ProcessTree) Observe(snapshot ProcessSnapshot) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.observe(snapshot)
}

func (t *ProcessTree) observe(snapshot ProcessSnapshot) {
	if !snapshot.at.After(t.lastScan) {
		return
	}
	t.lastScan = snapshot.at
	known := make(map[int]processInfo)
	var todo []int
	add := func(pid int, info processInfo) {
		known[pid] = info
		todo = append(todo, pid)
	}
	for pid, old := range t.known {
		if info, ok := snapshot.processes[pid]; ok && (old.started == 0 || info.started == old.started) {
			add(pid, info)
		}
	}
	if t.root != nil {
		if root, ok := snapshot.processes[t.root.Pid]; ok {
			if _, seen := known[t.root.Pid]; !seen {
				add(t.root.Pid, root)
			}
		}
	}
	for len(todo) > 0 {
		pid := todo[len(todo)-1]
		todo = todo[:len(todo)-1]
		for _, child := range snapshot.children[pid] {
			if _, seen := known[child]; !seen {
				add(child, snapshot.processes[child])
			}
		}
	}
	t.known = known
}

// Stop terminates the root process and any surviving descendants.
func (t *ProcessTree) Stop(exited <-chan struct{}) error {
	snapshot, err := SnapshotProcesses()
	if err == nil {
		t.Observe(snapshot)
	}
	if t.root != nil {
		kill := exec.Command("taskkill", "/PID", strconv.Itoa(t.root.Pid), "/T", "/F")
		kill.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
		_ = kill.Run()
		if killErr := t.root.Kill(); killErr != nil && !errors.Is(killErr, os.ErrProcessDone) {
			err = errors.Join(err, killErr)
		}
	}
	t.mu.Lock()
	for pid := range t.known {
		if pid == 0 || (t.root != nil && pid == t.root.Pid) {
			continue
		}
		kill := exec.Command("taskkill", "/PID", strconv.Itoa(pid), "/T", "/F")
		kill.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
		_ = kill.Run()
	}
	t.mu.Unlock()
	if exited != nil {
		select {
		case <-exited:
		case <-time.After(3 * time.Second):
		}
	}
	return err
}
