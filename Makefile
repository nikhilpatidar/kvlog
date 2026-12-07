.PHONY: build test bench fuzz lint demo clean
build:
	go build ./cmd/kvlog
test:
	go test -race ./...
bench:
	go test -bench=. ./...
fuzz:
	go test ./internal/wal -fuzz=FuzzDecode -fuzztime=30s
lint:
	gofmt -w . && go vet ./...
demo:
	./examples/demo.sh
clean:
	rm -f kvlog
