# Contributing

Run these before opening a pull request:

```sh
gofmt -l .
go vet ./...
go test -race ./...
go test ./internal/wal -fuzz=FuzzDecode -fuzztime=30s
```

`gofmt -l .` must print nothing. `make lint` is read-only; use `gofmt -w .` yourself when needed. Keep the module standard-library-only, preserve the public wrapper API, and add tests for recovery, concurrency, or protocol changes. Changes to the WAL or wire format must be documented in `docs/DESIGN.md`.
