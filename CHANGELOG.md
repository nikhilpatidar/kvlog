# Changelog

## 0.2.0

### Fixed

- Mid-log corruption is no longer silently dropped: recovery truncates only an incomplete final record and returns an error for a checksum or structural error. `Options.RecoverCorrupt` opts into truncating at the first bad record.
- Interval fsync now runs from a background syncer at `Options.FsyncInterval` (default 10 ms) instead of syncing only in `always` mode.
- `PutWithTTL` rejects negative durations, and `KV2 SET ... EX` requires a positive value.
- `KV2` commands are binary-safe: keys and values are length-prefixed and may contain spaces, newlines, and arbitrary bytes. Legacy text commands remain for text values.
- An oversized request line receives `-ERR line too long` before the connection closes.
- Replay streams the WAL through a bounded buffered reader instead of reading the whole file into memory.
- Compaction stores the WAL byte offset covered by the snapshot (snapshot version 2), so a crash after snapshot installation but before WAL replacement recovers correctly instead of resurrecting deleted keys.
- The tree is gofmt-clean, and `make lint` verifies formatting instead of rewriting files.

### Added

- Table-driven malformed-record tests, exhaustive torn-tail recovery, mid-log corruption coverage, concurrency under `-race`, injected-clock TTL tests, interval-syncer counting test, compaction crash-window test, binary TCP protocol tests, and graceful-shutdown persistence tests.
- Recovery and failure-injection hooks: `Options.RecoverCorrupt`, `Options.AfterSnapshotInstall`, and `Options.SyncHook`.

### Breaking changes

- None to the exported `kvlog` API. The new `Options` fields are additive; existing programs compile unchanged. Clients that relied on the old whitespace-splitting text behavior for values containing runs of spaces should use `KV2` to preserve the exact bytes.

## 0.1.0

Initial release with WAL durability, snapshots, TTLs, TCP server, CLI, and compaction.
