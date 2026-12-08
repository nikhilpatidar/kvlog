# Design

## Durability guarantees

kvlog has three fsync modes:

- `always` calls `fsync` before a write is acknowledged. A process crash after acknowledgement loses acknowledged data only if the storage device lies about cache flushes.
- `interval` (the default) calls `fsync` from a background goroutine every `Options.FsyncInterval`, which defaults to 10 ms. A process crash can lose every write acknowledged in the interval since the last successful sync; a machine power loss has the same window only up to the most recent successful `fsync`. This is a real data-loss window, not a bounded write-latency promise.
- `never` leaves syncing to the operating system. Process exit does not guarantee that written records reach stable storage.

`Close` performs a final sync unless the mode is `never`.

## WAL record format

All integers are little-endian.

```
+-------------+------+-----------+-----------+----------+-----------+-----+-------+--------+
| body length | type | key length| value len | TTL (ns) | created ns| key | value | CRC32C |
|   4 bytes   | 1 B  |  4 bytes  |  4 bytes  |  8 bytes |  8 bytes  |  K  |   V   | 4 bytes|
+-------------+------+-----------+-----------+----------+-----------+-----+-------+--------+
              ^
              +--- body length counts everything from here to the end of the CRC field
```

`type` is 1 for put, 2 for delete, and 3 for expire. The CRC32C (Castagnoli) covers the type through the value; it excludes the leading body length and the checksum itself. `TTL=0` means no expiry. Expiry is computed as `created + TTL`, so restart does not extend a key's lifetime.

## Recovery

Recovery streams the WAL through a fixed-size buffered reader. Each record is decoded in order:

1. An incomplete final record is a torn tail. The log is truncated to the last complete record and recovery succeeds.
2. A checksum or structural error before a torn tail is mid-log corruption. Recovery returns an error and leaves the file untouched by default.
3. `Options.RecoverCorrupt` opts into truncating at the first corrupt record. Valid data after the corruption is still discarded; use it only after taking a backup.

A snapshot records the WAL byte offset it covers (snapshot version 2). Replay skips records below that offset, which makes recovery correct after a crash between snapshot installation and WAL replacement.

## Compaction

Compaction holds the write mutex, writes live entries to `snapshot.tmp`, fsyncs it, renames it to `snapshot.snap`, fsyncs the directory, and only then installs a fresh `wal.log`. The snapshot's cutoff offset makes the intermediate state recoverable even if the process dies after the rename but before the WAL swap. The old WAL is closed and reopened only after the new empty log is synced and renamed.

## Wire protocol

The connection speaks newline-terminated commands. Protocol version 2 is selected per command with the `KV2` prefix. It exists because the original text commands cannot represent keys or values containing newlines and cannot distinguish a value ending in `EX 5` from an expiry clause.

```
KV2 SET <keylen> <vallen> [EX <seconds>]\n<key>\n<value>\n
KV2 GET <keylen>\n<key>\n
KV2 DEL <keylen>\n<key>\n
KV2 KEYS <prefixlen>\n<prefix>\n
KV2 PING\n
KV2 QUIT\n
KV2 COMPACT\n
```

`<keylen>`, `<vallen>`, and `<prefixlen>` are decimal byte counts. Each payload is followed by a newline delimiter. Values may contain spaces, newlines, and arbitrary bytes. `EX` must be positive.

Replies:

- `+OK`
- `-NOTFOUND`
- `+VALUE <n>\n<n bytes>\n`
- `+KEYS <n>\n`, then `<keylen>\n<key bytes>\n` repeated `n` times
- `+PONG`, `+BYE`
- `-ERR <message>`

The legacy commands `GET key`, `SET key value [EX seconds]`, `DEL key`, `KEYS prefix`, `COMPACT`, `PING`, and `QUIT` remain accepted for text-friendly values. They split on whitespace, so they are unsuitable for binary payloads.

A line larger than 1 MiB receives `-ERR line too long` and the connection is closed. Payload reads are bounded at 64 MiB.
