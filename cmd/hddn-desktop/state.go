package main

import (
	"context"
	"fmt"
	"time"

	"github.com/theskyinflames/hidden/internal/lib"
)

// appState is the window's durable state. The view reads and mutates it while
// building each frame; background operations write their results back through
// publish, never directly, because they finish on another goroutine.
type appState struct {
	mode   mode
	hide   hideForm
	reveal revealForm

	showAdvanced bool

	busy   bool
	status string // the last success message
	errMsg string // the last failure message

	// revealed is the recovered secret as a string, because that is what a
	// Label draws. It is masked unless showRevealed is set, and Clear drops it.
	revealed     string
	showRevealed bool

	// publish runs fn where it may safely mutate the state and then asks for
	// a new frame. In the app it takes Shirei's frame lock; tests run fn
	// directly.
	publish func(fn func())
}

func newAppState(publish func(fn func())) *appState {
	return &appState{
		mode:    modeHide,
		hide:    newHideForm(),
		publish: publish,
	}
}

// setMode switches between Hide and Reveal, dropping any revealed secret and
// stale messages so they never linger behind the other view.
func (s *appState) setMode(m mode) {
	if s.mode == m {
		return
	}
	s.mode = m
	s.clearRevealed()
	s.status, s.errMsg = "", ""
}

func (s *appState) clearRevealed() {
	s.revealed = ""
	s.showRevealed = false
}

func (s *appState) start() {
	s.busy = true
	s.status, s.errMsg = "", ""
}

func (s *appState) fail(err error) {
	s.status = ""
	s.errMsg = err.Error()
}

// startHide validates the Hide form and, if it is complete, runs the hide off
// the UI goroutine: Argon2id takes long enough that blocking the frame would
// freeze the window. The seed fields are cleared on every attempt; the secret
// only once it has been hidden.
func (s *appState) startHide() {
	if s.busy {
		return
	}
	req, err := s.hide.request()
	s.hide.clearSeeds()
	if err != nil {
		s.fail(err)
		return
	}
	s.start()
	go func() {
		defer req.wipe()
		out, err := hide(context.Background(), req)
		s.publish(func() {
			s.busy = false
			if err != nil {
				s.fail(err)
				return
			}
			s.hide.Secret = ""
			s.status = fmt.Sprintf("Secret hidden in %s (key derivation took %s).",
				out.output, out.derive.Round(time.Millisecond))
		})
	}()
}

// startReveal validates the Reveal form and recovers the secret off the UI
// goroutine. The seed field is cleared on every attempt.
func (s *appState) startReveal() {
	if s.busy {
		return
	}
	req, err := s.reveal.request()
	s.reveal.Seed = ""
	if err != nil {
		s.fail(err)
		return
	}
	s.start()
	s.clearRevealed()
	go func() {
		plaintext, err := reveal(context.Background(), req)
		lib.Wipe(req.seed)
		var text string
		if err == nil {
			text = string(plaintext)
			lib.Wipe(plaintext)
		}
		s.publish(func() {
			s.busy = false
			if err != nil {
				s.fail(err)
				return
			}
			s.revealed = text
			s.status = "Secret revealed."
		})
	}()
}
