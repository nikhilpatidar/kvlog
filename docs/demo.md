# Demo transcript

Executed with Go 1.23.12 on Linux amd64 from the repository root:

```text
$ ./examples/demo.sh
+OK
+OK
+OK
data survived SIGKILL: yes
+KEYS 1
durable
+OK
WAL bytes before compaction: 132
WAL bytes after compaction: 0
```

The demo wrote two keys, deleted the temporary key, killed the server with `SIGKILL`, restarted it, retrieved the durable key successfully, listed the surviving keys, and compacted the store. The key count after restart was 1: `durable` survived and `temporary` remained deleted. The active WAL shrank from 132 bytes to 0 bytes after compaction; live state was retained in `snapshot.snap`.
