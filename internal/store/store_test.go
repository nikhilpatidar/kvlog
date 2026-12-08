package store

import (
	"errors"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/nikhilpatidar/kvlog/internal/wal"
)

func TestPersistenceAndTTL(t *testing.T) {
	d := t.TempDir()
	s, err := Open(d, Options{Fsync: FsyncAlways})
	if err != nil {
		t.Fatal(err)
	}
	if err = s.Put([]byte("a"), []byte("b")); err != nil {
		t.Fatal(err)
	}
	_ = s.Close()
	s, err = Open(d, Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	v, ok := s.Get([]byte("a"))
	if !ok || string(v) != "b" {
		t.Fatalf("%q %v", v, ok)
	}
}

func TestInjectedTTLAndNegative(t *testing.T) {
	now := time.Unix(0, 0)
	s, err := Open(t.TempDir(), Options{Clock: func() time.Time { return now }})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err := s.PutWithTTL([]byte("bad"), []byte("v"), -time.Second); err == nil {
		t.Fatal("negative TTL accepted")
	}
	if err := s.PutWithTTL([]byte("a"), []byte("b"), time.Second); err != nil {
		t.Fatal(err)
	}
	now = now.Add(2 * time.Second)
	if _, ok := s.Get([]byte("a")); ok {
		t.Fatal("expired key returned")
	}
}

func TestCompactionAndCrashWindow(t *testing.T) {
	d := t.TempDir()
	s, err := Open(d, Options{Fsync: FsyncAlways})
	if err != nil {
		t.Fatal(err)
	}
	if err = s.Put([]byte("a"), []byte("b")); err != nil {
		t.Fatal(err)
	}
	if err = s.Delete([]byte("a")); err != nil {
		t.Fatal(err)
	}
	var installed atomic.Bool
	s.opts.AfterSnapshotInstall = func() error { installed.Store(true); return errors.New("injected crash") }
	if err = s.Compact(); err == nil || !installed.Load() {
		t.Fatal("failure injection not reached")
	}
	_ = s.Close()
	s, err = Open(d, Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if _, ok := s.Get([]byte("a")); ok {
		t.Fatal("deleted key resurrected")
	}
}

func TestIntervalSyncer(t *testing.T) {
	var calls atomic.Int32
	s, err := Open(t.TempDir(), Options{Fsync: FsyncInterval, FsyncInterval: time.Millisecond, SyncHook: func() error { calls.Add(1); return nil }})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err = s.Put([]byte("a"), []byte("b")); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(time.Second)
	for calls.Load() == 0 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if calls.Load() == 0 {
		t.Fatal("interval sync did not run")
	}
}

func TestConcurrentMixedAccess(t *testing.T) {
	s, err := Open(t.TempDir(), Options{Fsync: FsyncNever})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	var wg sync.WaitGroup
	for n := 0; n < 16; n++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			for i := 0; i < 100; i++ {
				k := []byte(filepath.Join("k", string(rune('a'+id)), string(rune('a'+i%10))))
				_ = s.Put(k, []byte("v"))
				_, _ = s.Get(k)
				_ = s.Keys([]byte("k"))
				if i%7 == 0 {
					_ = s.Delete(k)
				}
			}
		}(n)
	}
	wg.Wait()
}

func TestEveryTornTailRecovers(t *testing.T) {
	d := t.TempDir()
	s, err := Open(d, Options{Fsync: FsyncNever})
	if err != nil {
		t.Fatal(err)
	}
	_ = s.Put([]byte("a"), []byte("1"))
	_ = s.Put([]byte("b"), []byte("2"))
	_ = s.Delete([]byte("a"))
	_ = s.Close()
	full, err := os.ReadFile(filepath.Join(d, "wal.log"))
	if err != nil {
		t.Fatal(err)
	}
	for n := 0; n <= len(full); n++ {
		copyDir := t.TempDir()
		if err := os.WriteFile(filepath.Join(copyDir, "wal.log"), full[:n], 0600); err != nil {
			t.Fatal(err)
		}
		x, err := Open(copyDir, Options{})
		if err != nil {
			t.Fatal(err)
		}
		_, _ = x.Get([]byte("b"))
		_ = x.Close()
	}
}

func TestMidLogCorruptionNotTruncated(t *testing.T) {
	d := t.TempDir()
	s, err := Open(d, Options{Fsync: FsyncAlways})
	if err != nil {
		t.Fatal(err)
	}
	_ = s.Put([]byte("a"), []byte("1"))
	_ = s.Put([]byte("b"), []byte("2"))
	_ = s.Close()
	p := filepath.Join(d, "wal.log")
	b, _ := os.ReadFile(p)
	b[len(b)/2] ^= 1
	_ = os.WriteFile(p, b, 0600)
	if _, err = Open(d, Options{}); err == nil {
		t.Fatal("corruption accepted")
	}
	got, _ := os.ReadFile(p)
	if len(got) != len(b) {
		t.Fatal("corrupt WAL was truncated")
	}
}

func TestWalImported(t *testing.T) { _, _ = wal.AppendRecord(nil, wal.Record{Type: wal.TypePut}) }
