// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/browsers"
	youtubelogin "github.com/nicholas-fedor/gofi/internal/source/youtube/login"
	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/accounts"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
)

// keptPlain draws the form of an Edit YouTube dialog and returns its text.
//
// Parameters:
//   - t: the test.
//   - f: the form.
//
// Returns:
//   - string: the text.
func keptPlain(t *testing.T, f *Form) string {
	t.Helper()

	pal := designtest.Palette(t)
	height := dialogHeight + nameRows
	cv := canvas.New(dialogWidth, height, pal.Base)
	titled(f).Draw(cv, &layout.Rect{Col: 0, Row: 0, Width: dialogWidth, Height: height}, pal)

	return cv.Plain()
}

// TestYouTubeEditKeptGoogle covers the Edit dialog of a source that keeps a Google sign-in. The
// checked Google row shows the kept client ID, and unchanged in the secret field. A save with them
// signs in to nothing. Unchecking and checking the row again signs in to nothing either. The
// secret field in focus shows no unchanged. A source that keeps none reads its client from no
// store.
func TestYouTubeEditKeptGoogle(t *testing.T) {
	t.Parallel()

	both := youtubelogin.Login{Cookies: &browsers.Cookies{Browser: "brave", Profile: ""}, Channel: "nick", Google: true}
	adder := newFakeYouTube(t)
	f := ytEdit(t, adder, both)

	assert.Equal(t, accounts.BoardClientID, f.clientID.Text())
	assert.Contains(t, keptPlain(t, f), form.UnchangedCopy)
	assert.False(t, f.signsIn(), "the kept client signs in to nothing")

	f.toggle(googleControl)
	assert.NotContains(t, keptPlain(t, f), form.UnchangedCopy, "an unchecked row shows no unchanged")

	f.toggle(googleControl)
	assert.False(t, f.signsIn(), "checking the row again reuses the kept sign-in")

	f.focus = secretControl
	assert.NotContains(t, keptPlain(t, f), form.UnchangedCopy, "the field in focus shows its caret")

	req := f.Submit()
	require.NotNil(t, req)
	assert.False(t, req.Code, "no device step runs")
	assert.Equal(t, signin.MethodNone, req.Method)
	assert.Equal(t, youtubelogin.GoogleOn, req.In.Text[youtubelogin.FieldGoogle], "the save keeps the Google sign-in")

	f.clientID = form.NewInput("another-client")
	assert.True(t, f.signsIn(), "a new client signs in")

	none := newFakeYouTube(t)
	cookies := ytEdit(t, none, boardCookiesLogin())

	assert.NotContains(t, none.Called(), "client", "a source that keeps no Google sign-in reads no client")
	assert.True(t, cookies.clientID.Empty(), "nothing fills the client fields")
}

// TestYouTubeLandClient covers the kept client ID landing: one that could not be read leaves the
// field as it is, and one the user typed first stays.
func TestYouTubeLandClient(t *testing.T) {
	t.Parallel()

	f := ytAdd(t, newFakeYouTube(t), accounts.Ways{Google: true})

	f.landClient(&clientMsg{err: errors.New("locked"), owner: f, id: secrets.New("kept")})
	assert.True(t, f.clientID.Empty())

	f.clientID = form.NewInput("typed")
	f.landClient(&clientMsg{err: nil, owner: f, id: secrets.New("kept")})
	assert.Equal(t, "typed", f.clientID.Text())
	assert.Equal(t, "kept", f.keptID.Reveal())
}
