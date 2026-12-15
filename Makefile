.PHONY: build test check demo worker-demo
build:
	mkdir -p bin
	go build -trimpath -o bin/heimdall ./cmd/heimdall

test:
	go test ./...

check:
	go vet ./...
	go test -race ./...

demo: build
	@toolroot=$$(go env GOROOT) && PATH="$$toolroot/bin:$$PATH" ./bin/heimdall run 'Create a hello world function' --config examples/mock/heimdall.yaml

worker-demo: build
	@toolroot=$$(go env GOROOT) && PATH="$$toolroot/bin:$$PATH" ./bin/heimdall worker-demo 'Implement Hello' --file greeting.go --file greeting_test.go
