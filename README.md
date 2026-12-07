# kvlog

`kvlog` is a small durable embedded key-value store with a concurrent TCP interface. It uses an append-only CRC32C WAL, crash-tail recovery, snapshots, compaction, and TTLs.

## Build and use

```sh
go build ./cmd/kvlog
kvlog serve --dir ./data --addr 127.0.0.1:6380 --fsync interval
kvlog client --addr 127.0.0.1:6380 SET hello world
kvlog client --addr 127.0.0.1:6380 GET hello
```

Fsync modes are `always`, `interval` (the default, 10ms), and `never`. A committed write in `always` mode is handed to the operating system only after `fsync`; interval mode batches syncs and is suitable when a small durability window is acceptable. The text protocol supports `GET`, `SET key value [EX seconds]`, `DEL`, `KEYS prefix`, `COMPACT`, `PING`, and `QUIT`.

## Packages

The root package is the embeddable API. `internal/wal` contains framing and log I/O; `internal/store` owns recovery, TTLs, and compaction; `internal/server` implements the line protocol.

## Development

`make test`, `make bench`, `make fuzz`, `make lint`, and `make demo` are provided. The project requires Go 1.22 or newer and has no external dependencies.
