// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package toast

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/audio/output"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
)

// errRefused is a failure with no fixed toast copy of its own, such as a refused controller call.
var errRefused = errors.New("refused")

// TestFail covers pushing the toast of a failure. It pushes an error toast with the failure's
// copy, which has no timer and keeps the failure's text for the log. It pushes nothing for a
// failure that needs no toast.
func TestFail(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		var stack Stack

		assert.Nil(t, stack.Fail(fmt.Errorf("seek: %w", queue.ErrNothingPlaying), ask.PlayTitle))
		assert.Empty(t, stack.shown)

		assert.Nil(t, stack.Fail(fmt.Errorf("audio output: %w: busy", output.ErrDevice), ask.PlayTitle))
		assert.Equal(t, []item{{
			Shown: time.Now(), Title: "Audio device unavailable", Body: "Run gofi doctor",
			Failure: "audio output: audio device failed: busy", Kind: ask.Error,
		}}, stack.shown)
	})
}

// TestFailBrief covers the toast of a failure the user moves past at once, such as a station that
// would not play. It pushes an error toast with the failure's copy that leaves after a warning's
// time. It pushes nothing for a failure that needs no toast.
func TestFailBrief(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		var stack Stack

		assert.Nil(t, stack.FailBrief(context.Canceled, ask.PlayTitle))
		assert.Empty(t, stack.shown)

		start := time.Now()
		failed := &queue.PlayError{Err: errRefused, Op: "open", Title: "Talk Radio Europe", ID: 1}
		timer := stack.FailBrief(failed, ask.PlayTitle)
		assert.Equal(t, []item{{
			Shown: start, Expires: start.Add(warningTimeout), Title: "Could not play Talk Radio Europe",
			Body: ask.FailureBody(nil), Failure: failed.Error(), Kind: ask.Error,
		}}, stack.shown)

		tick := runTick(t, timer)
		assert.Equal(t, warningTimeout, tick.At.Sub(start))

		stack.Tick(tick)
		assert.Empty(t, stack.shown, "the error leaves with its timer")
	})
}

// TestSignInTitle covers the titles of a sign in warning: a server of a kind that links is not
// linked by its kind's label, and any other server needs sign in by its name.
func TestSignInTitle(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "Plex not linked", NotLinkedTitle("Plex"))
	assert.Equal(t, "attic needs sign in", SignInTitle("attic"))
}
