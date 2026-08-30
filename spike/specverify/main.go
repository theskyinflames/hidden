// Command specverify decodes every committed conformance vector using the
// spec-only decoder in spike/specdecoder, and prints what happened.
//
//	go run ./spike/specverify [spec-vectors-dir]
//
// The same check runs automatically as spike/specdecoder's test; this command
// exists for the readable output when working on SPEC.md by hand.
package main

import (
	"fmt"
	"os"

	"github.com/theskyinflames/hidden/spike/specdecoder"
)

func main() {
	dir := "spec-vectors"
	if len(os.Args) > 1 {
		dir = os.Args[1]
	}

	results, err := specdecoder.CheckAll(dir)
	if err != nil {
		fmt.Fprintln(os.Stderr, "ERROR:", err)
		os.Exit(1)
	}

	failed := 0
	for _, r := range results {
		switch {
		case !r.OK:
			failed++
			fmt.Printf("  FAIL  %-22s %v\n", r.Vector.ID, r.Err)
		case r.Vector.Expect == "failure":
			fmt.Printf("  ok    %-22s rejected as required (%v)\n", r.Vector.ID, r.Err)
		default:
			fmt.Printf("  ok    %-22s recovered %d bytes\n", r.Vector.ID, r.Recovered)
		}
	}

	if failed > 0 {
		fmt.Fprintf(os.Stderr, "\n%d of %d vectors failed — SPEC.md and the implementation disagree\n", failed, len(results))
		os.Exit(1)
	}
	fmt.Printf("\nPASS: the spec-only decoder handled all %d vectors\n", len(results))
}
