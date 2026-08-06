default: test lint

build:
	go build -o bin/hidden ./cmd/hidden

# Build the browser adapter into web/ (see WASM.md / WASM_API.md / web/README.md)
# and copy the matching wasm_exec.js from this Go toolchain, so the committed JS
# harness stays in lockstep with the module and the toolchain.
wasm:
	GOOS=js GOARCH=wasm go build -o web/hidden.wasm ./cmd/hidden-wasm
	rm -f web/wasm_exec.js
	cp "$(shell go env GOROOT)/lib/wasm/wasm_exec.js" web/wasm_exec.js
	chmod u+w web/wasm_exec.js

install:
	cd cmd/hidden && go install .

test:
	go test -race ./...

lint:
	golangci-lint run
	go mod tidy -v
