// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package designtest

import (
	"fmt"
	"runtime"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
)

// recordingTB is a test that records the failures it is told of.
//
// FailNow ends the goroutine that calls it, as it does for a test. A test can then check how an
// assertion fails.
type recordingTB struct {
	testing.TB

	// failures are the failures it was told of.
	failures []string
}

// Errorf records a failure.
//
// Parameters:
//   - format: the failure's format.
//   - args: the values the format takes.
func (r *recordingTB) Errorf(format string, args ...any) {
	r.failures = append(r.failures, fmt.Sprintf(format, args...))
}

// FailNow ends the goroutine that calls it.
func (*recordingTB) FailNow() {
	runtime.Goexit()
}

// TestAssertSignIn covers the check of an ask for a sign-in again against the key of its source.
//
// A sign-in to the source passes. A sign-in to another source fails once. A message that asks for
// no sign-in fails at once, before the key is checked.
func TestAssertSignIn(t *testing.T) {
	t.Parallel()

	signIn := func(key string) ask.SignInSourceMsg {
		return ask.SignInSourceMsg{
			Kind: "plex", Source: ask.Source{Key: key, Name: "", URL: "", User: "", Method: ""},
		}
	}

	tests := []struct {
		msg      tea.Msg
		name     string
		failures int
	}{
		{name: "sign-in to the source", msg: signIn("plex:1"), failures: 0},
		{name: "sign-in to another source", msg: signIn("plex:2"), failures: 1},
		{name: "no sign-in", msg: ask.AgainMsg{Key: "plex:1"}, failures: 1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			recorder := &recordingTB{TB: t, failures: nil}
			done := make(chan struct{})

			go func() {
				defer close(done)

				//nolint:testifylint // The recorder takes the failures, and its FailNow ends this goroutine.
				AssertSignIn(recorder, "plex:1", tt.msg)
			}()

			<-done

			assert.Len(t, recorder.failures, tt.failures)
		})
	}
}
