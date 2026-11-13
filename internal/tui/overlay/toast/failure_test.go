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

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/audio/output"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
)

// errRefused stands in for a failure no toast names, such as a refused controller call.
var errRefused = errors.New("refused")

// TestFail covers pushing the toast of a failure. It pushes an error toast with the failure's
// copy, which has no timer. It pushes nothing for a failure that needs no toast.
func TestFail(t *testing.T) {
	t.Parallel()

	var stack Stack

	assert.Nil(t, stack.Fail(fmt.Errorf("seek: %w", queue.ErrNothingPlaying), ask.PlayTitle))
	assert.Empty(t, stack.Shown())

	assert.Nil(t, stack.Fail(fmt.Errorf("audio output: %w: busy", output.ErrDevice), ask.PlayTitle))
	assert.Equal(t, []Item{{Title: "Audio device unavailable", Body: "Run gofi doctor", Kind: ask.Error}}, stack.Shown())
}

// TestFailBrief covers the toast of a failure the user moves past at once, such as a station that
// would not play. It pushes an error toast with the failure's copy that leaves after a warning's
// time. It pushes nothing for a failure that needs no toast.
func TestFailBrief(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		var stack Stack

		assert.Nil(t, stack.FailBrief(context.Canceled, ask.PlayTitle))
		assert.Empty(t, stack.Shown())

		start := time.Now()
		failed := &queue.PlayError{Err: errRefused, Op: "open", Title: "Talk Radio Europe", ID: 1}
		timer := stack.FailBrief(failed, ask.PlayTitle)
		assert.Equal(t, []Item{{
			Expires: start.Add(warningTimeout), Title: "Could not play Talk Radio Europe", Body: ask.LogBody, Kind: ask.Error,
		}}, stack.Shown())

		tick := runTick(t, timer)
		assert.Equal(t, warningTimeout, tick.At.Sub(start))

		stack.Tick(tick)
		assert.Empty(t, stack.Shown(), "the error leaves with its timer")
	})
}

// TestSignInTitle covers the title of a sign in warning: Plex is not linked, and any other
// server needs sign in by its name.
func TestSignInTitle(t *testing.T) {
	t.Parallel()

	assert.Equal(t, PlexTitle, SignInTitle(accounts.KindPlex, "Living room"))
	assert.Equal(t, "attic needs sign in", SignInTitle(accounts.KindSubsonic, "attic"))
}
