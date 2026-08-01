default: test lint

build:
	go build -o bin/hidden ./cmd/hidden

# Build the browser adapter (see WASM.md / WASM_API.md). Pairs with the
# matching wasm_exec.js from this Go toolchain (GOROOT/lib/wasm/wasm_exec.js).
wasm:
	GOOS=js GOARCH=wasm go build -o bin/hidden.wasm ./cmd/hidden-wasm

install:
	cd cmd/hidden && go install .

test:
	go test -race ./...

lint:
	golangci-lint run
	go mod tidy -v
