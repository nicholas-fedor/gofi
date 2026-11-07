// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package account

import (
	"errors"
	"testing"

	youtubekind "github.com/nicholas-fedor/gofi/internal/source/kinds/youtube"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/source/kinds/youtube/browsers"
	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/accounts"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
)

// keptPlain draws an Edit YouTube dialog and returns its text.
//
// Parameters:
//   - t: the test.
//   - d: the dialog.
//
// Returns:
//   - string: the text.
func keptPlain(t *testing.T, d *Dialog) string {
	t.Helper()

	pal := designtest.Palette(t)
	height := dialogHeight + nameRows
	cv := canvas.New(dialogWidth, height, pal.Base)
	d.Draw(cv, &layout.Rect{Col: 0, Row: 0, Width: dialogWidth, Height: height}, pal)

	return cv.Plain()
}

// TestYouTubeEditKeptGoogle covers the Edit dialog of a source that keeps a Google sign-in. The
// checked Google row shows the kept client ID, and unchanged in the secret field. A save with them
// signs in to nothing. Unchecking and checking the row again signs in to nothing either. The
// secret field in focus shows no unchanged. A source that keeps none reads its client from no
// store.
func TestYouTubeEditKeptGoogle(t *testing.T) {
	t.Parallel()

	both := youtubekind.Login{Cookies: &browsers.Cookies{Browser: "brave", Profile: ""}, Channel: "nick", Google: true}
	adder := newFakeYouTube(t)
	d, f := ytEdit(t, adder, both)

	assert.Equal(t, accounts.BoardClientID, f.clientID.Text())
	assert.Contains(t, keptPlain(t, d), form.UnchangedCopy)
	assert.False(t, f.signsIn(), "the kept client signs in to nothing")

	f.toggle(googleControl)
	assert.NotContains(t, keptPlain(t, d), form.UnchangedCopy, "an unchecked row shows no unchanged")

	f.toggle(googleControl)
	assert.False(t, f.signsIn(), "checking the row again reuses the kept sign-in")

	f.focus = secretControl
	assert.NotContains(t, keptPlain(t, d), form.UnchangedCopy, "the field in focus shows its caret")

	_, closed := land(t, d, ytSubmit(d))
	assert.True(t, closed)
	assert.NotContains(t, adder.Called(), "start", "no device step runs")

	f.clientID = form.NewInput("another-client")
	assert.True(t, f.signsIn(), "a new client signs in")

	none := newFakeYouTube(t)
	_, cookies := ytEdit(t, none, boardCookiesLogin())

	assert.NotContains(t, none.Called(), "client", "a source that keeps no Google sign-in reads no client")
	assert.True(t, cookies.clientID.Empty(), "nothing fills the client fields")
}

// TestYouTubeLandClient covers the kept client ID landing: one that could not be read leaves the
// field as it is, and one the user typed first stays.
func TestYouTubeLandClient(t *testing.T) {
	t.Parallel()

	_, f := ytAdd(t, newFakeYouTube(t), youtubekind.ModeGoogle)

	f.landClient(&clientMsg{err: errors.New("locked"), owner: f, id: secrets.New("kept")})
	assert.True(t, f.clientID.Empty())

	f.clientID = form.NewInput("typed")
	f.landClient(&clientMsg{err: nil, owner: f, id: secrets.New("kept")})
	assert.Equal(t, "typed", f.clientID.Text())
	assert.Equal(t, "kept", f.keptID.Reveal())
}
