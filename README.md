# kvlog

`kvlog` is a small durable embedded key-value store with a concurrent TCP interface. It uses an append-only CRC32C write-ahead log, crash-tail recovery, snapshots, compaction, and TTLs, and depends on nothing outside the Go standard library.

## Build and use

```sh
go build ./cmd/kvlog
kvlog serve --dir ./data --addr 127.0.0.1:6380 --fsync interval
kvlog client --addr 127.0.0.1:6380 SET hello world
kvlog client --addr 127.0.0.1:6380 GET hello
```

Fsync modes are `always`, `interval` (the default, 10 ms), and `never`. In `always` mode a write is not acknowledged until it has been fsynced. In `interval` mode a background syncer fsyncs every 10 ms by default, so a process crash can lose writes acknowledged since the last successful sync. `never` leaves flushing to the operating system. See [docs/DESIGN.md](docs/DESIGN.md) for the exact loss windows.

## Wire protocol

The `KV2` protocol is binary-safe: keys and values are length-prefixed, so spaces, newlines, and arbitrary bytes round-trip.

```
KV2 SET <keylen> <vallen> [EX <seconds>]\n<key>\n<value>\n
KV2 GET <keylen>\n<key>\n
KV2 DEL <keylen>\n<key>\n
KV2 KEYS <prefixlen>\n<prefix>\n
KV2 COMPACT\n
KV2 PING\n
KV2 QUIT\n
```

Replies are `+OK`, `-NOTFOUND`, `+VALUE <n>\n<n bytes>\n`, `+KEYS <n>\n` followed by `<keylen>\n<key bytes>\n` per key, `+PONG`, `+BYE`, or `-ERR <message>`. The legacy text commands `GET key`, `SET key value [EX seconds]`, `DEL key`, `KEYS prefix`, `COMPACT`, `PING`, and `QUIT` remain for text-friendly values. Requests over 1 MiB receive `-ERR line too long`.

## Packages

The root package is the embeddable API. `internal/wal` owns record framing, CRC32C validation, and log I/O; `internal/store` owns streaming replay, TTLs, sweeper and interval-syncer lifecycles, and compaction; `internal/server` implements the wire protocols and graceful shutdown.

## Development

```sh
make build
make test     # go test -race ./...
make bench
make fuzz     # 30-second FuzzDecode run
make lint     # gofmt -l check (must be empty) plus go vet
make demo
```

The project requires Go 1.22 or newer and has no external dependencies. CI runs Go 1.22 and 1.23.
