// Package kvlog provides a durable, embeddable byte-string key-value store.
package kvlog

import "github.com/nikhilpatidar/kvlog/internal/store"

// Store is the embedded key-value store.
type Store = store.Store

// Options configures a Store.
type Options = store.Options

// FsyncMode selects how aggressively writes are flushed to stable storage.
type FsyncMode = store.FsyncMode

const (
	FsyncInterval = store.FsyncInterval
	FsyncAlways   = store.FsyncAlways
	FsyncNever    = store.FsyncNever
)

// Open opens or creates a store rooted at dir.
func Open(dir string, opts Options) (*Store, error) { return store.Open(dir, opts) }

// ParseFsyncMode converts a command-line fsync mode name to a FsyncMode.
func ParseFsyncMode(s string) (FsyncMode, error) {
	switch s {
	case "always":
		return FsyncAlways, nil
	case "interval":
		return FsyncInterval, nil
	case "never":
		return FsyncNever, nil
	default:
		return 0, &parseError{s}
	}
}

type parseError struct{ s string }

func (e *parseError) Error() string { return "unknown fsync mode: " + e.s }
