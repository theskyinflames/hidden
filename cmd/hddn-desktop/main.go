// Command hddn-desktop is the native desktop front end for hddn: the same
// hide/reveal use cases as the CLI and the browser app, in a local window
// built with the Shirei GUI framework. Nothing leaves the machine.
//
// `hddn-desktop -png out.png` renders one settled frame headlessly and exits,
// which is how the layout is checked without opening a window.
package main

import (
	"flag"
	"fmt"
	"os"

	"go.hasen.dev/shirei"
	"go.hasen.dev/shirei/app"
)

const winW, winH = 720, 760

func main() {
	png := flag.String("png", "", "render one settled frame to `path` and exit")
	revealMode := flag.Bool("reveal", false, "start in Reveal mode (useful with -png)")
	flag.Parse()

	st := newAppState(func(fn func()) {
		shirei.WithFrameLock(fn)
		shirei.RequestNextFrame()
	})
	if *revealMode {
		st.setMode(modeReveal)
	}
	frame := func() { rootView(st) }

	if *png != "" {
		if err := shirei.RenderToPNG(*png, winW, winH, frame); err != nil {
			fmt.Fprintln(os.Stderr, "ERROR: render:", err)
			os.Exit(1)
		}
		return
	}

	app.SetupWindow("hddn", winW, winH)
	app.Run(frame)
}
