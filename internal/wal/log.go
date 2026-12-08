package wal

import (
	"io"
	"os"
	"path/filepath"
)

type Log struct {
	f    *os.File
	path string
}

func Open(path string) (*Log, error) {
	f, e := os.OpenFile(path, os.O_CREATE|os.O_RDWR|os.O_APPEND, 0600)
	if e != nil {
		return nil, e
	}
	return &Log{f: f, path: path}, nil
}
func (l *Log) Append(p []byte) error { _, e := l.f.Write(p); return e }
func (l *Log) Sync() error           { return l.f.Sync() }
func (l *Log) Size() (int64, error) {
	s, e := l.f.Stat()
	if e != nil {
		return 0, e
	}
	return s.Size(), nil
}
func (l *Log) Truncate(n int64) error {
	if e := l.f.Truncate(n); e != nil {
		return e
	}
	_, e := l.f.Seek(0, io.SeekEnd)
	return e
}
func (l *Log) Close() error { return l.f.Close() }
func (l *Log) Path() string { return l.path }
func SyncDir(dir string) error {
	f, e := os.Open(filepath.Clean(dir))
	if e != nil {
		return e
	}
	defer f.Close()
	return f.Sync()
}
