# Architecture

The store has a map protected by `sync.RWMutex`, a write mutex for mutation ordering, and a log mutex for file operations. Writers serialize their WAL append through the write mutex; readers take only the map read lock and never wait on disk I/O. A background sweeper writes expire tombstones for TTL keys, and an interval-mode background syncer flushes the active log on `Options.FsyncInterval`.

`internal/wal` owns the record framing, CRC32C validation, and log file operations. `internal/store` owns snapshot loading, streaming replay, the in-memory map, TTLs, sweeper/syncer lifecycles, and compaction. The root `kvlog` package re-exports the stable embedded API. `internal/server` owns the per-connection goroutines and the v1/v2 wire protocols; shutdown closes the listener, expires outstanding reads, and waits for all handlers. The CLI is a thin process wrapper that installs signal handling and closes the store after server shutdown.

The compaction path and its snapshot cutoff metadata are documented in [DESIGN.md](DESIGN.md).
