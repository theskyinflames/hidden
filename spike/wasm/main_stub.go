//go:build !(js && wasm)

// This stub lets `go build ./...` and the test suite stay green on the host
// toolchain, where the real spike adapter (main_wasm.go, which imports
// syscall/js) cannot compile. Build the real thing with:
//
//	GOOS=js GOARCH=wasm go build -o app.wasm ./spike/wasm
package main

import "fmt"

func main() {
	fmt.Println("hidden-wasm is a js/wasm spike; build with: GOOS=js GOARCH=wasm go build -o app.wasm ./spike/wasm")
}
