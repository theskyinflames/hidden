package main

import (
	"strings"

	"go.hasen.dev/shirei/ext/darkmode"

	// Dot imports are Shirei's house style: view code reads as a layout
	// description rather than a wall of package qualifiers.
	. "go.hasen.dev/shirei"         //nolint:staticcheck // ST1001: see above
	. "go.hasen.dev/shirei/widgets" //nolint:staticcheck // ST1001: see above
)

// imageExts are the carrier formats lib.LoadImage decodes. Reveal accepts only
// PNG: a stego image re-encoded as JPEG has lost its hidden low bits.
var (
	carrierExts = []string{"png", "jpg", "jpeg"}
	stegoExts   = []string{"png"}
)

// rootView builds the whole window from st. It follows the OS appearance
// every frame; darkmode.OSDarkMode is an atomic read once initialised.
func rootView(st *appState) {
	SetDarkMode(darkmode.OSDarkMode())

	Container(Attrs(Viewport, UseSurface(SurfaceCanvas)), func() {
		header(st)
		Element(Attrs(Expand, FixHeight(1), Background(0, 0, 50, 0.2)))
		Container(Attrs(Viewport, Pad(20), Gap(14)), func() {
			switch st.mode {
			case modeReveal:
				revealView(st)
			default:
				hideView(st)
			}
			feedback(st)
		})
	})
}

func header(st *appState) {
	Container(Attrs(Row, CrossMid, Expand, Pad2(12, 20), Gap(12), UseSurface(SurfaceToolbar)), func() {
		Container(Attrs(Gap(2)), func() {
			Label("hddn", FontSize(20), FontWeight(WeightBold))
			Label("Hide an encrypted secret inside a photo", FontSize(12))
		})
		Filler(1)
		m := st.mode
		NextButtonDisabled(st.busy)
		if SegmentedControl(&m, func() {
			SegmentedCell("Hide", modeHide)
			SegmentedCell("Reveal", modeReveal)
		}) && !st.busy {
			st.setMode(m)
		}
	})
}

func hideView(st *appState) {
	f := &st.hide

	field("Carrier image (PNG or JPEG)", func() {
		DirectoryBrowseExt(&f.Carrier, FileBrowserAttrs{
			Title:       "Choose a carrier image",
			Files:       true,
			Exts:        carrierExts,
			NoAutoFocus: true,
		})
	})

	field("Save as", func() {
		Container(Attrs(Row, CrossMid, Gap(12), Expand), func() {
			Container(Attrs(Grow(1), Expand), func() {
				textInput(&f.Output, inputOpts{placeholder: placeholderOr(defaultOutputPath(strings.TrimSpace(f.Carrier)), "output.png")})
			})
			CheckBox(&f.Overwrite, "Overwrite")
		})
	})

	field("Secret", func() {
		attrs := DefaultMultilineTextInputAttrs()
		attrs.NoAutoFocus = true
		attrs.Placeholder = "The text to hide: a password, recovery phrase, API key…"
		TextInputExt(&f.Secret, attrs)
	})

	Container(Attrs(Row, Gap(12), Expand), func() {
		Container(Attrs(Grow(1), Expand), func() {
			field("Seed", func() { textInput(&f.Seed, inputOpts{masked: true, placeholder: "passphrase"}) })
		})
		Container(Attrs(Grow(1), Expand), func() {
			field("Confirm seed", func() { textInput(&f.Confirm, inputOpts{masked: true, placeholder: "passphrase again"}) })
		})
	})

	CheckBox(&st.showAdvanced, "Advanced settings")
	if st.showAdvanced {
		advanced(f)
	}

	Container(Attrs(Row, CrossMid, Gap(12)), func() {
		NextButtonType(ButtonPrimary)
		NextButtonDisabled(st.busy)
		if Button(TypLockClosed, "Hide secret") {
			st.startHide()
		}
		if st.busy {
			BusyDots()
			Label("Deriving key and hiding…", TextColor(0, 0, 50, 1))
		}
	})
}

func advanced(f *hideForm) {
	Container(Attrs(Expand, Pad(12), Gap(10), Corners(6), UseSurface(SurfacePanel), BorderWidth(1)), func() {
		Container(Attrs(Row, Gap(12), Expand), func() {
			numberField("Argon2 memory (MiB)", &f.ArgonMemMiB)
			numberField("Argon2 passes", &f.ArgonTime)
			numberField("Argon2 threads", &f.ArgonThreads)
			numberField("Max dimension (px)", &f.MaxDimension)
		})
		Label("Higher Argon2 cost means a stronger key and a slower hide. The parameters are stored in the image, "+
			"so reveal needs no settings. Max dimension downscales the carrier first for a smaller output; 0 or blank keeps it as is.",
			FontSize(11), TextColor(0, 0, 50, 1))
	})
}

func revealView(st *appState) {
	f := &st.reveal

	field("Image (PNG made by hddn)", func() {
		DirectoryBrowseExt(&f.Stego, FileBrowserAttrs{
			Title:       "Choose an image to reveal",
			Files:       true,
			Exts:        stegoExts,
			NoAutoFocus: true,
		})
	})

	field("Seed", func() { textInput(&f.Seed, inputOpts{masked: true, placeholder: "passphrase"}) })

	Container(Attrs(Row, CrossMid, Gap(12)), func() {
		NextButtonType(ButtonPrimary)
		NextButtonDisabled(st.busy)
		if Button(TypLockOpen, "Reveal secret") {
			st.startReveal()
		}
		if st.busy {
			BusyDots()
			Label("Deriving key and revealing…", TextColor(0, 0, 50, 1))
		}
	})

	if st.revealed != "" {
		revealedSecret(st)
	}
}

func revealedSecret(st *appState) {
	Container(Attrs(Expand, Pad(12), Gap(10), Corners(6), UseSurface(SurfacePanel), BorderWidth(1)), func() {
		Label("Revealed secret", FontSize(12), FontWeight(WeightBold))
		text := st.revealed
		if !st.showRevealed {
			text = strings.Repeat("•", min(len([]rune(text)), 32))
		}
		Container(Attrs(Expand, Pad(10), Corners(4), UseSurface(SurfaceCanvas)), func() {
			Label(text, Fonts(Monospace...))
		})
		Container(Attrs(Row, Gap(8)), func() {
			label := "Show"
			if st.showRevealed {
				label = "Hide"
			}
			if CtrlButton(TypEye, label, true) {
				st.showRevealed = !st.showRevealed
			}
			if CtrlButton(SymCopy, "Copy", true) {
				RequestTextCopy(st.revealed)
				st.status = "Secret copied to the clipboard. Clear the clipboard when you are done with it."
			}
			if CtrlButton(TypTimes, "Clear", true) {
				st.clearRevealed()
				st.status = ""
			}
		})
	})
}

// feedback shows the outcome of the last operation.
func feedback(st *appState) {
	switch {
	case st.errMsg != "":
		Label(st.errMsg, TextColor(0, 70, 48, 1))
	case st.status != "":
		Label(st.status, TextColor(125, 45, 36, 1))
	}
}

// field stacks a caption over its control.
func field(caption string, control func()) {
	Container(Attrs(Expand, Gap(4)), func() {
		Label(caption, FontSize(12), FontWeight(WeightBold))
		control()
	})
}

func numberField(caption string, buf *string) {
	Container(Attrs(Grow(1), Expand), func() {
		field(caption, func() { textInput(buf, inputOpts{}) })
	})
}

type inputOpts struct {
	masked      bool
	placeholder string
}

func textInput(buf *string, o inputOpts) {
	attrs := DefaultTextInputAttrs()
	attrs.NoAutoFocus = true
	attrs.Masked = o.masked
	attrs.Placeholder = o.placeholder
	TextInputExt(buf, attrs)
}

func placeholderOr(s, fallback string) string {
	if s == "" {
		return fallback
	}
	return s
}
