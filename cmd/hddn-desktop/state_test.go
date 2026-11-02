package main

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"go.hasen.dev/shirei"
)

// syncState returns an appState whose publish runs on the test goroutine: the
// background operation hands its result over the returned channel and the
// test applies it, so there is no shared-memory race to reason about.
func syncState(t *testing.T) (*appState, func()) {
	t.Helper()
	results := make(chan func(), 1)
	st := newAppState(func(fn func()) { results <- fn })
	wait := func() {
		t.Helper()
		(<-results)()
	}
	return st, wait
}

func TestAppStateHideThenReveal(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	st, wait := syncState(t)
	st.hide = cheapForm(writeCarrier(t, dir, 64, 64), filepath.Join(dir, "out.png"))
	secret := st.hide.Secret

	st.startHide()
	require.True(t, st.busy)
	require.Empty(t, st.hide.Seed, "seeds are dropped as soon as the operation starts")
	require.Empty(t, st.hide.Confirm)
	wait()
	require.False(t, st.busy)
	require.Empty(t, st.errMsg)
	require.Contains(t, st.status, "out.png")
	require.Empty(t, st.hide.Secret, "the secret is dropped once hidden")

	st.setMode(modeReveal)
	require.Empty(t, st.status, "switching modes clears stale messages")
	st.reveal = revealForm{Stego: filepath.Join(dir, "out.png"), Seed: "s3cr3t seed"}
	st.startReveal()
	require.Empty(t, st.reveal.Seed)
	wait()
	require.Empty(t, st.errMsg)
	require.Equal(t, secret, st.revealed)
	require.False(t, st.showRevealed, "a revealed secret starts masked")

	st.setMode(modeHide)
	require.Empty(t, st.revealed, "leaving Reveal drops the revealed secret")
}

func TestAppStateValidationFailure(t *testing.T) {
	t.Parallel()
	st, _ := syncState(t)
	st.hide.Seed, st.hide.Confirm = "a", "b"

	st.startHide()
	require.False(t, st.busy, "an invalid form never starts work")
	require.Equal(t, "choose a carrier image", st.errMsg)
	require.Empty(t, st.hide.Seed, "seeds are dropped even when validation fails")
}

func TestAppStateWrongSeed(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	st, wait := syncState(t)
	st.hide = cheapForm(writeCarrier(t, dir, 64, 64), filepath.Join(dir, "out.png"))
	st.startHide()
	wait()

	st.setMode(modeReveal)
	st.reveal = revealForm{Stego: filepath.Join(dir, "out.png"), Seed: "nope"}
	st.startReveal()
	wait()
	require.Contains(t, st.errMsg, "wrong seed")
	require.Empty(t, st.revealed)
}

// TestRootViewRenders builds every screen headlessly, which catches layout
// code that panics and keeps the views compiling against the framework.
func TestRootViewRenders(t *testing.T) {
	screens := map[string]func(*appState){
		"hide":     func(*appState) {},
		"advanced": func(st *appState) { st.showAdvanced = true; st.errMsg = "the seeds do not match" },
		"reveal":   func(st *appState) { st.setMode(modeReveal); st.busy = true },
		"revealed": func(st *appState) { st.setMode(modeReveal); st.revealed = "secret"; st.status = "Secret revealed." },
		"shown":    func(st *appState) { st.setMode(modeReveal); st.revealed = "secret"; st.showRevealed = true },
	}
	for name, setup := range screens {
		t.Run(name, func(t *testing.T) {
			st := newAppState(func(fn func()) { fn() })
			setup(st)
			img := shirei.RenderToImage(winW, winH, func() { rootView(st) })
			require.NotNil(t, img)
			require.False(t, img.Bounds().Empty())
		})
	}
}
