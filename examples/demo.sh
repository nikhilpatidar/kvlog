#!/bin/sh
set -eu
root=$(mktemp -d); trap 'rm -rf "$root"' EXIT
go build -o "$root/kvlog" ./cmd/kvlog
"$root/kvlog" serve --dir "$root/data" --addr 127.0.0.1:0 2>"$root/addr" & pid=$!
sleep .2; addr=$(head -n1 "$root/addr")
"$root/kvlog" client --addr "$addr" SET durable yes
"$root/kvlog" client --addr "$addr" SET temporary value EX 60
"$root/kvlog" client --addr "$addr" DEL temporary
before=$(wc -c < "$root/data/wal.log")
kill -KILL "$pid" 2>/dev/null || true
"$root/kvlog" serve --dir "$root/data" --addr 127.0.0.1:0 2>"$root/addr2" & pid=$!
sleep .2; addr=$(head -n1 "$root/addr2")
value=$("$root/kvlog" client --addr "$addr" GET durable)
case "$value" in *yes*) echo "data survived SIGKILL: yes";; *) echo "data survived SIGKILL: no"; exit 1;; esac
"$root/kvlog" client --addr "$addr" KEYS
"$root/kvlog" client --addr "$addr" COMPACT
after=$(wc -c < "$root/data/wal.log")
printf 'WAL bytes before compaction: %s\nWAL bytes after compaction: %s\n' "$before" "$after"
kill "$pid" 2>/dev/null || true; wait "$pid" 2>/dev/null || true
