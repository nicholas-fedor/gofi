// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube/browsers"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// YouTubeClient records the call with the key and returns the board's client ID, or err.
//
// Parameters:
//   - key: the source's key.
//
// Returns:
//   - secrets.Secret: the client ID.
//   - error: err.
func (f *fakeYouTube) YouTubeClient(_ context.Context, key string) (secrets.Secret, error) {
	f.record("client " + key)

	if f.err != nil {
		return secrets.Secret{}, f.err
	}

	return secrets.New(boardClientID), nil
}

// keptPlain draws an Edit YouTube dialog and returns its text.
//
// Parameters:
//   - t: the test.
//   - d: the dialog.
//
// Returns:
//   - string: the text.
func keptPlain(t *testing.T, d *youtubeDialog) string {
	t.Helper()

	pal := designtest.Palette(t)
	height := youtubeHeight + youtubeNameRows
	cv := canvas.New(youtubeWidth, height, pal.Base)
	d.Draw(cv, &layout.Rect{Col: 0, Row: 0, Width: youtubeWidth, Height: height}, pal)

	return cv.Plain()
}

// TestYouTubeEditKeptGoogle covers the Edit dialog of a source that keeps a Google sign-in: the
// checked Google row shows the kept client ID and unchanged in the secret field, a save with
// them signs in to nothing, unchecking and checking the row again signs in to nothing either,
// and the secret field in focus shows no unchanged. A source that keeps none reads its client
// from no store.
func TestYouTubeEditKeptGoogle(t *testing.T) {
	t.Parallel()

	both := youtube.Login{Cookies: &browsers.Cookies{Browser: "brave", Profile: ""}, Channel: "nick", Google: true}
	adder := newFakeYouTube(t)
	d := youtubeEdit(t, adder, both)

	assert.Equal(t, boardClientID, d.clientID.Text())
	assert.Contains(t, keptPlain(t, d), form.UnchangedCopy)
	assert.False(t, d.signsIn(), "the kept client signs in to nothing")

	d.toggle(youtubeGoogleControl)
	assert.NotContains(t, keptPlain(t, d), form.UnchangedCopy, "an unchecked row shows no unchanged")

	d.toggle(youtubeGoogleControl)
	assert.False(t, d.signsIn(), "checking the row again reuses the kept sign-in")

	d.focus = youtubeSecretControl
	assert.NotContains(t, keptPlain(t, d), form.UnchangedCopy, "the field in focus shows its caret")

	_, closed := ytLanded(t, d, d.add())
	assert.True(t, closed)
	assert.NotContains(t, adder.called(), "start", "no device step runs")

	d.clientID = form.NewInput("another-client")
	assert.True(t, d.signsIn(), "a new client signs in")

	none := newFakeYouTube(t)
	cookies := youtubeEdit(t, none, boardCookiesLogin())

	assert.NotContains(t, none.called(), "client", "a source that keeps no Google sign-in reads no client")
	assert.True(t, cookies.clientID.Empty(), "nothing fills the client fields")
}
