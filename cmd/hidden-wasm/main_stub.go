//go:build !(js && wasm)

// This stub lets `go build ./...`, `go vet`, and the test suite stay green on
// the host toolchain, where the real adapter (main_wasm.go, which imports
// syscall/js) cannot compile. Build the real module with:
//
//	GOOS=js GOARCH=wasm go build -o hidden.wasm ./cmd/hidden-wasm
package main

import "fmt"

func main() {
	fmt.Println("hidden-wasm is the js/wasm browser adapter; build with: GOOS=js GOARCH=wasm go build -o hidden.wasm ./cmd/hidden-wasm")
}
