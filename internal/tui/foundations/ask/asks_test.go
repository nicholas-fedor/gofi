// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package ask

import (
	"context"
	"errors"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback/sleep"
)

// TestAsk covers the command of an ask delivering the ask itself, as the TUI then takes it in.
func TestAsk(t *testing.T) {
	t.Parallel()

	cmd := Ask(AddSourceMsg{Kind: "subsonic"})
	require.NotNil(t, cmd)
	assert.Equal(t, AddSourceMsg{Kind: "subsonic"}, cmd())
}

// TestThemeOutcomes covers a theme saved and a theme kept each returning the dialog that asked and
// the call's number. The dialog uses them to take in its current call alone.
func TestThemeOutcomes(t *testing.T) {
	t.Parallel()

	owner := new(int)

	asked, gen := ThemeSavedMsg{Owner: owner, Gen: 3}.Call()
	assert.Same(t, owner, asked)
	assert.Equal(t, uint64(3), gen)

	asked, gen = ThemeKeptMsg{Owner: owner, Gen: 2}.Call()
	assert.Same(t, owner, asked)
	assert.Equal(t, uint64(2), gen)
}

// ctxKey keys the value that tells the test's context apart.
type ctxKey struct{}

// TestUnder covers work running under the context Under was given, only once its command runs,
// and delivering the work's message.
func TestUnder(t *testing.T) {
	t.Parallel()

	ctx := context.WithValue(t.Context(), ctxKey{}, "root")
	ran := false

	cmd := Under(ctx)(func(got context.Context) tea.Msg {
		ran = true

		return got.Value(ctxKey{})
	})
	require.NotNil(t, cmd)
	assert.False(t, ran, "the work waits for its command")
	assert.Equal(t, "root", cmd())
	assert.True(t, ran)
}

// TestCalling covers a controller call running under the context of the runner it was given, only
// once its command runs.
//
// A failed call delivers its error as a CallFailedMsg, and one that succeeds delivers nothing.
func TestCalling(t *testing.T) {
	t.Parallel()

	ctx := context.WithValue(t.Context(), ctxKey{}, "root")
	refused := errors.New("refused")
	call := Calling(Under(ctx))

	var seen any

	cmd := call(func(got context.Context) error {
		seen = got.Value(ctxKey{})

		return refused
	})
	require.NotNil(t, cmd)
	assert.Nil(t, seen, "the call waits for its command")
	assert.Equal(t, CallFailedMsg{Err: refused}, cmd())
	assert.Equal(t, "root", seen)

	assert.Nil(t, call(func(context.Context) error { return nil })(), "a call that succeeds delivers nothing")
}

// TestSleepMsgTimer covers the timer each choice of the sleep timer sets: a wait counting from
// now, the end of the track, and off.
func TestSleepMsgTimer(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, time.December, 4, 22, 0, 0, 0, time.UTC)

	assert.Equal(t, sleep.In(now, 30*time.Minute), SleepMsg{Wait: 30 * time.Minute, TrackEnd: false}.Timer(now))
	assert.Equal(t, sleep.Timer{At: time.Time{}, TrackEnd: true}, SleepMsg{Wait: 0, TrackEnd: true}.Timer(now))
	assert.False(t, SleepMsg{Wait: 0, TrackEnd: false}.Timer(now).On(), "neither turns the timer off")
}
