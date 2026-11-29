package main

import (
	"fmt"
	"log"
	"os"
	"runtime/debug"
	"sync"
)

const (
	logMaxBytes     int64 = 2 << 20
	logBackupSuffix       = ".1"
)

func openLogFile(path string, maxBytes int64) (*os.File, error) {
	if info, err := os.Stat(path); err == nil && info.Size() >= maxBytes {
		backup := path + logBackupSuffix
		_ = os.Remove(backup)
		_ = os.Rename(path, backup)
	}
	return os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
}

type rotatingLogWriter struct {
	mu       sync.Mutex
	path     string
	maxBytes int64
	file     *os.File
	size     int64
	onRotate func(*os.File)
}

func newRotatingLogWriter(path string, maxBytes int64, onRotate func(*os.File)) (*rotatingLogWriter, error) {
	f, err := openLogFile(path, maxBytes)
	if err != nil {
		return nil, err
	}
	var size int64
	if info, err := f.Stat(); err == nil {
		size = info.Size()
	}
	return &rotatingLogWriter{
		path:     path,
		maxBytes: maxBytes,
		file:     f,
		size:     size,
		onRotate: onRotate,
	}, nil
}

func (w *rotatingLogWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.file == nil {
		return 0, os.ErrClosed
	}
	if w.maxBytes > 0 && w.size+int64(len(p)) > w.maxBytes {
		if err := w.rotateLocked(); err != nil {
			return 0, err
		}
	}
	n, err := w.file.Write(p)
	w.size += int64(n)
	return n, err
}

func (w *rotatingLogWriter) rotateLocked() error {
	if w.file != nil {
		_ = w.file.Close()
		w.file = nil
	}
	backup := w.path + logBackupSuffix
	_ = os.Remove(backup)
	_ = os.Rename(w.path, backup)
	f, err := os.OpenFile(w.path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	w.file = f
	w.size = 0
	if w.onRotate != nil {
		w.onRotate(f)
	}
	return nil
}

func (w *rotatingLogWriter) File() *os.File {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.file
}

func (w *rotatingLogWriter) Close() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.file == nil {
		return nil
	}
	err := w.file.Close()
	w.file = nil
	return err
}

func recoverLog(where string) {
	if r := recover(); r != nil {
		log.Printf("fastDictionary: panic in %s: %v\n%s", where, r, debug.Stack())
	}
}

func (a *app) logText(s string, n int) string {
	if a != nil && a.store != nil && a.store.Get().LogSelectionText {
		return fmt.Sprintf("%q", truncateFor(s, n))
	}
	return fmt.Sprintf("<%d 字符，未记录>", len([]rune(s)))
}
