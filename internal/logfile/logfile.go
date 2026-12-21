// Package logfile keeps ccdr's log on disk when the admin page turns it on, in a few files of bounded size.
package logfile

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"ccdr/internal/logbuf"
)

const (
	// MaxBytes is how large ccdr.log grows before it is moved aside and a new one begins.
	MaxBytes = 10 << 20
	// Keep is how many moved-aside files stay: ccdr.1.log is the newest of them.
	Keep = 3
)

// Writer is an io.Writer that appends to the log file while it is on and drops writes while it is off.
// A write never fails: losing a line on disk must not stop the line reaching the terminal or the admin page.
type Writer struct {
	mu   sync.Mutex
	dir  string
	max  int64
	file *os.File
	size int64
}

// New returns a Writer for dir that starts off.
func New(dir string) *Writer { return &Writer{dir: dir, max: MaxBytes} }

// Dir returns the folder the files go in.
func (w *Writer) Dir() string { return w.dir }

// Path returns the file being written.
func (w *Writer) Path() string { return filepath.Join(w.dir, "ccdr.log") }

func (w *Writer) old(n int) string { return filepath.Join(w.dir, fmt.Sprintf("ccdr.%d.log", n)) }

// Enabled reports whether lines go to disk.
func (w *Writer) Enabled() bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.file != nil
}

// SetEnabled opens or closes the file. Opening fails if the folder or file cannot be written.
func (w *Writer) SetEnabled(on bool) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if !on {
		return w.closeLocked()
	}
	if w.file != nil {
		return nil
	}
	return w.openLocked()
}

// Close stops writing.
func (w *Writer) Close() error { return w.SetEnabled(false) }

func (w *Writer) openLocked() error {
	if err := os.MkdirAll(w.dir, 0o700); err != nil {
		return err
	}
	f, err := os.OpenFile(w.Path(), os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	info, err := f.Stat()
	if err != nil {
		f.Close()
		return err
	}
	w.file, w.size = f, info.Size()
	return nil
}

func (w *Writer) closeLocked() error {
	if w.file == nil {
		return nil
	}
	err := w.file.Close()
	w.file, w.size = nil, 0
	return err
}

func (w *Writer) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.file == nil {
		return len(p), nil
	}
	if w.size > 0 && w.size+int64(len(p)) > w.max {
		w.rotateLocked()
		if w.file == nil {
			return len(p), nil
		}
	}
	n, _ := w.file.Write([]byte(logbuf.Redact(string(p))))
	w.size += int64(n)
	return len(p), nil
}

// rotateLocked moves ccdr.log to ccdr.1.log, the older ones one further, and drops the oldest.
func (w *Writer) rotateLocked() {
	_ = w.closeLocked()
	_ = os.Remove(w.old(Keep))
	for n := Keep - 1; n >= 1; n-- {
		_ = os.Rename(w.old(n), w.old(n+1))
	}
	_ = os.Rename(w.Path(), w.old(1))
	_ = w.openLocked() // if it cannot reopen, lines go to the terminal and the admin page only
}
