# Design

Each WAL record is a little-endian 4-byte body length followed by type (1), key length (4), value length (4), TTL nanoseconds (8), creation time Unix nanoseconds (8), key, value, and a CRC32C (4). The checksum covers all body fields except the checksum itself.

Recovery scans complete records in order and stops at the first incomplete or invalid record, truncating the file at the last valid offset. This makes later appends independent of a torn tail. TTLs store an absolute creation timestamp plus duration, so restart does not extend them.

Compaction writes a checksummed snapshot to a temporary file, syncs and renames it, then replaces the WAL with an empty synced log. Writers are serialized during the sequence. Readers use the map lock only and never hold it during disk I/O. Rename and directory sync rely on POSIX atomic rename semantics.
