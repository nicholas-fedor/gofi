// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package soundcloud

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/sources/soundcloud"
	"github.com/nicholas-fedor/gofi/internal/sources/soundcloud/soundcloudtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/signin"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
)

// boardSoundCloudKey is the key of the boards' SoundCloud source.
const boardSoundCloudKey = "soundcloud:6"

// testSource is a source as the tests' adder hands it back, which the dialog passes on.
type testSource struct {
	// key is the source's key.
	key string
}

// newFake returns an adder against a fresh fake SoundCloud, which adds the boards' source.
func newFake(t *testing.T) *designtest.SoundCloud[testSource] {
	t.Helper()

	return designtest.NewSoundCloud(t, testSource{key: boardSoundCloudKey})
}

// deps returns the dialogs' dependencies over adder, with their calls run at once under the
// test's context.
func deps(t *testing.T, adder *designtest.SoundCloud[testSource]) Deps[testSource] {
	t.Helper()

	return Deps[testSource]{Parent: t.Context(), Adder: adder, Renamer: adder, Run: designtest.Run(t)}
}

// boardSource returns the boards' SoundCloud source, by key and name.
func boardSource() *signin.Source {
	return &signin.Source{Key: boardSoundCloudKey, Name: soundcloud.Name, URL: "", User: ""}
}

// formDialog returns Add SoundCloud over adder with the fake's app typed in and the focus on the
// client secret.
func formDialog(t *testing.T, adder *designtest.SoundCloud[testSource]) *Dialog[testSource] {
	t.Helper()

	d := New(deps(t, adder))
	t.Cleanup(d.Release)

	d.Paste(soundcloudtest.ClientID)
	d.Key("tab", "")
	d.Paste(soundcloudtest.ClientSecret)

	return d
}

// startedDialog returns Add SoundCloud over adder with its sign-in started and waiting, and the
// wait's command, which the test runs when it chooses.
func startedDialog(t *testing.T, adder *designtest.SoundCloud[testSource]) (*Dialog[testSource], tea.Cmd) {
	t.Helper()

	d := formDialog(t, adder)

	start, closed := d.Key(keymap.Enter, "")
	require.False(t, closed)
	require.NotNil(t, start)

	wait, closed, ok := d.Land(start())
	require.True(t, ok)
	require.False(t, closed)
	require.NotNil(t, wait)
	require.Equal(t, phaseAuthorize, d.phase)

	return d, wait
}

// TestSoundCloudDialogStart covers Add source starting the sign-in once: the app reaches the
// adder as typed, a second press while the start runs starts nothing, and the started sign-in
// shows the wait with the address field in focus and the fields kept.
func TestSoundCloudDialogStart(t *testing.T) {
	t.Parallel()

	adder := newFake(t)
	d := formDialog(t, adder)

	start, _ := d.Key(keymap.Enter, "")
	require.NotNil(t, start)

	again, _ := d.Key(keymap.Enter, "")
	assert.Nil(t, again, "a start in flight starts nothing more")

	wait, _, ok := d.Land(start())
	require.True(t, ok)
	require.NotNil(t, wait)
	assert.Equal(t, phaseAuthorize, d.phase)
	assert.Equal(t, addressControl, d.focus.At)
	assert.Equal(t, soundcloudtest.ClientSecret, d.secret.Text(), "the fields keep what was typed")
	assert.Equal(t, []string{"start " + soundcloudtest.ClientID}, adder.Called())
}
