# Architecture

The store has a map protected by `sync.RWMutex`, a write mutex for mutation ordering, and a log mutex for file operations. The server owns one goroutine per connection and waits for handlers during shutdown. The CLI is a thin process wrapper around these APIs.
