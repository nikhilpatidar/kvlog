package store

import (
	"bufio"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/nikhilpatidar/kvlog/internal/wal"
)

type FsyncMode int

const (
	FsyncInterval FsyncMode = iota
	FsyncAlways
	FsyncNever
)

type Options struct {
	Fsync                FsyncMode
	FsyncInterval        time.Duration
	SweepInterval        time.Duration
	Clock                func() time.Time
	RecoverCorrupt       bool
	AfterSnapshotInstall func() error
	SyncHook             func() error
}

type entry struct {
	value     []byte
	expiresAt time.Time
}

type Store struct {
	dir        string
	mu         sync.RWMutex
	writeMu    sync.Mutex
	logMu      sync.Mutex
	data       map[string]entry
	log        *wal.Log
	opts       Options
	stop       chan struct{}
	workers    sync.WaitGroup
	once       sync.Once
	replaySkip int64
}

func Open(dir string, opts Options) (*Store, error) {
	if opts.Clock == nil {
		opts.Clock = time.Now
	}
	if opts.FsyncInterval <= 0 {
		opts.FsyncInterval = 10 * time.Millisecond
	}
	if opts.SweepInterval <= 0 {
		opts.SweepInterval = time.Second
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	s := &Store{dir: dir, data: make(map[string]entry), opts: opts, stop: make(chan struct{})}
	if err := s.loadSnapshot(); err != nil {
		return nil, err
	}
	l, err := wal.Open(filepath.Join(dir, "wal.log"))
	if err != nil {
		return nil, err
	}
	s.log = l
	if err = s.replay(); err != nil {
		_ = l.Close()
		return nil, err
	}
	s.workers.Add(2)
	go s.sweeper()
	go s.syncer()
	return s, nil
}

func (s *Store) loadSnapshot() error {
	b, err := os.ReadFile(filepath.Join(s.dir, "snapshot.snap"))
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if len(b) < 12 {
		return errors.New("corrupt snapshot header")
	}
	version := binary.LittleEndian.Uint32(b[8:])
	if string(b[:8]) != "KVLOGSNP" || (version != 1 && version != 2) {
		return errors.New("corrupt snapshot header")
	}
	off := 12
	if version == 2 {
		if len(b) < 20 {
			return errors.New("corrupt snapshot header")
		}
		s.replaySkip = int64(binary.LittleEndian.Uint64(b[12:]))
		off = 20
	}
	for off < len(b) {
		r, n, err := wal.Decode(b[off:])
		if err != nil {
			return fmt.Errorf("corrupt snapshot: %w", err)
		}
		if r.Type != wal.TypePut {
			return errors.New("corrupt snapshot record")
		}
		s.data[string(r.Key)] = entry{append([]byte(nil), r.Value...), s.expiry(r)}
		off += n
	}
	return nil
}

func readRecord(r *bufio.Reader) (wal.Record, int64, error) {
	var h [4]byte
	_, err := io.ReadFull(r, h[:])
	if err != nil {
		if errors.Is(err, io.EOF) {
			return wal.Record{}, 0, io.EOF
		}
		return wal.Record{}, 0, wal.ErrIncomplete
	}
	body := int(binary.LittleEndian.Uint32(h[:]))
	if body < 29 {
		return wal.Record{}, 4, wal.ErrCorrupt
	}
	buf := make([]byte, 4+body)
	copy(buf, h[:])
	if _, err = io.ReadFull(r, buf[4:]); err != nil {
		return wal.Record{}, 4, wal.ErrIncomplete
	}
	rec, _, err := wal.Decode(buf)
	return rec, int64(len(buf)), err
}

func (s *Store) replay() error {
	f, err := os.Open(s.log.Path())
	if err != nil {
		return err
	}
	defer f.Close()
	r := bufio.NewReaderSize(f, 64*1024)
	var offset int64
	for {
		rec, n, err := readRecord(r)
		if err == nil {
			if offset >= s.replaySkip {
				s.apply(rec)
			}
			offset += n
			continue
		}
		if errors.Is(err, io.EOF) {
			return nil
		}
		if errors.Is(err, wal.ErrIncomplete) {
			if err := s.log.Truncate(offset); err != nil {
				return err
			}
			return nil
		}
		if s.opts.RecoverCorrupt {
			if err := s.log.Truncate(offset); err != nil {
				return err
			}
			return nil
		}
		return fmt.Errorf("WAL corruption at offset %d: %w", offset, err)
	}
}

func (s *Store) expiry(r wal.Record) time.Time {
	if r.TTL <= 0 {
		return time.Time{}
	}
	return time.Unix(0, r.CreatedAt).Add(r.TTL)
}
func (s *Store) apply(r wal.Record) {
	switch r.Type {
	case wal.TypePut:
		s.data[string(r.Key)] = entry{append([]byte(nil), r.Value...), s.expiry(r)}
	case wal.TypeDelete, wal.TypeExpire:
		delete(s.data, string(r.Key))
	}
}

func (s *Store) sync() error {
	if s.opts.SyncHook != nil {
		return s.opts.SyncHook()
	}
	return s.log.Sync()
}
func (s *Store) syncer() {
	defer s.workers.Done()
	if s.opts.Fsync != FsyncInterval {
		<-s.stop
		return
	}
	t := time.NewTicker(s.opts.FsyncInterval)
	defer t.Stop()
	for {
		select {
		case <-t.C:
			s.logMu.Lock()
			_ = s.sync()
			s.logMu.Unlock()
		case <-s.stop:
			return
		}
	}
}

func (s *Store) mutate(r wal.Record) error {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	b, err := wal.AppendRecord(nil, r)
	if err != nil {
		return err
	}
	s.logMu.Lock()
	before, _ := s.log.Size()
	err = s.log.Append(b)
	if err == nil && s.opts.Fsync == FsyncAlways {
		err = s.sync()
	}
	if err != nil {
		_ = s.log.Truncate(before)
	}
	s.logMu.Unlock()
	if err != nil {
		return err
	}
	s.mu.Lock()
	s.apply(r)
	s.mu.Unlock()
	return nil
}

func (s *Store) Put(k, v []byte) error { return s.PutWithTTL(k, v, 0) }
func (s *Store) PutWithTTL(k, v []byte, ttl time.Duration) error {
	if len(k) == 0 {
		return errors.New("empty key")
	}
	if ttl < 0 {
		return errors.New("TTL must be non-negative")
	}
	return s.mutate(wal.Record{Type: wal.TypePut, Key: append([]byte(nil), k...), Value: append([]byte(nil), v...), TTL: ttl, CreatedAt: s.opts.Clock().UnixNano()})
}
func (s *Store) Delete(k []byte) error {
	if len(k) == 0 {
		return errors.New("empty key")
	}
	return s.mutate(wal.Record{Type: wal.TypeDelete, Key: append([]byte(nil), k...)})
}
func (s *Store) Get(k []byte) ([]byte, bool) {
	s.mu.RLock()
	e, ok := s.data[string(k)]
	s.mu.RUnlock()
	if !ok {
		return nil, false
	}
	if !e.expiresAt.IsZero() && !s.opts.Clock().Before(e.expiresAt) {
		_ = s.Delete(k)
		return nil, false
	}
	return append([]byte(nil), e.value...), true
}
func (s *Store) Keys(prefix []byte) [][]byte {
	now := s.opts.Clock()
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([][]byte, 0)
	for k, e := range s.data {
		if len(prefix) <= len(k) && k[:len(prefix)] == string(prefix) && (e.expiresAt.IsZero() || now.Before(e.expiresAt)) {
			out = append(out, []byte(k))
		}
	}
	return out
}
func (s *Store) sweeper() {
	defer s.workers.Done()
	t := time.NewTicker(s.opts.SweepInterval)
	defer t.Stop()
	for {
		select {
		case <-t.C:
			now := s.opts.Clock()
			s.mu.RLock()
			keys := make([][]byte, 0)
			for k, e := range s.data {
				if !e.expiresAt.IsZero() && !now.Before(e.expiresAt) {
					keys = append(keys, []byte(k))
				}
			}
			s.mu.RUnlock()
			for _, k := range keys {
				_ = s.mutate(wal.Record{Type: wal.TypeExpire, Key: k})
			}
		case <-s.stop:
			return
		}
	}
}

func (s *Store) Compact() error {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	now := s.opts.Clock()
	s.mu.RLock()
	keys := make([]string, 0)
	entries := make([]entry, 0)
	for k, e := range s.data {
		if e.expiresAt.IsZero() || now.Before(e.expiresAt) {
			keys = append(keys, k)
			entries = append(entries, e)
		}
	}
	s.mu.RUnlock()
	tmp := filepath.Join(s.dir, "snapshot.tmp")
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	s.logMu.Lock()
	old := s.log
	oldSize, sizeErr := old.Size()
	s.logMu.Unlock()
	if sizeErr != nil {
		_ = f.Close()
		return sizeErr
	}
	if err == nil {
		_, err = f.Write(append([]byte("KVLOGSNP"), []byte{2, 0, 0, 0}...))
	}
	if err == nil {
		var marker [8]byte
		binary.LittleEndian.PutUint64(marker[:], uint64(oldSize))
		_, err = f.Write(marker[:])
	}
	for i, e := range entries {
		if err != nil {
			break
		}
		ttl := time.Duration(0)
		if !e.expiresAt.IsZero() {
			ttl = e.expiresAt.Sub(now)
		}
		b, e2 := wal.AppendRecord(nil, wal.Record{Type: wal.TypePut, Key: []byte(keys[i]), Value: e.value, TTL: ttl, CreatedAt: now.UnixNano()})
		if e2 != nil {
			err = e2
			break
		}
		_, err = f.Write(b)
	}
	if err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	if err = os.Rename(tmp, filepath.Join(s.dir, "snapshot.snap")); err != nil {
		return err
	}
	if err = wal.SyncDir(s.dir); err != nil {
		return err
	}
	if s.opts.AfterSnapshotInstall != nil {
		if err = s.opts.AfterSnapshotInstall(); err != nil {
			return err
		}
	}
	s.logMu.Lock()
	defer s.logMu.Unlock()
	current := s.log
	np := filepath.Join(s.dir, "wal.log.new")
	nl, err := wal.Open(np)
	if err == nil {
		err = s.syncLog(nl)
	}
	if err == nil {
		err = nl.Close()
	}
	if err == nil {
		err = os.Rename(np, filepath.Join(s.dir, "wal.log"))
	}
	if err == nil {
		err = wal.SyncDir(s.dir)
	}
	if err == nil {
		_ = current.Close()
		s.log, err = wal.Open(filepath.Join(s.dir, "wal.log"))
	}
	return err
}
func (s *Store) syncLog(l *wal.Log) error {
	if s.opts.SyncHook != nil {
		return l.Sync()
	}
	return l.Sync()
}
func (s *Store) LogSize() (int64, error) { s.logMu.Lock(); defer s.logMu.Unlock(); return s.log.Size() }
func (s *Store) Close() error {
	s.once.Do(func() {
		close(s.stop)
		s.workers.Wait()
		s.logMu.Lock()
		if s.opts.Fsync != FsyncNever {
			_ = s.sync()
		}
		_ = s.log.Close()
		s.logMu.Unlock()
	})
	return nil
}
