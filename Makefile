.PHONY: build test bench fuzz lint demo clean
build:
	go build ./cmd/kvlog
test:
	go test -race ./...
bench:
	go test ./... -run '^$$' -bench='Benchmark(Put$$|Get$$|PutNoFsync$$)' -benchtime=1s
fuzz:
	go test ./internal/wal -fuzz=FuzzDecode -fuzztime=30s
lint:
	test -z "$$(gofmt -l .)" && go vet ./...
demo:
	./examples/demo.sh
clean:
	rm -f kvlog
