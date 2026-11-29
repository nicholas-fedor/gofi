// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package accounts

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/browsers"
	youtubelogin "github.com/nicholas-fedor/gofi/internal/source/youtube/login"
)

// TestWaysOf covers the ways of each sign-in: none, the browser's cookies, the Google account and
// both.
func TestWaysOf(t *testing.T) {
	t.Parallel()

	cookies := &browsers.Cookies{Browser: browsers.FallbackBrowser, Profile: ""}

	assert.Equal(t, Ways{}, WaysOf(youtubelogin.Login{}))
	assert.Equal(t, Ways{Cookies: true}, WaysOf(youtubelogin.Login{Cookies: cookies}))
	assert.Equal(t, Ways{Google: true}, WaysOf(youtubelogin.Login{Google: true}))
	assert.Equal(t, Ways{Cookies: true, Google: true}, WaysOf(youtubelogin.Login{Cookies: cookies, Google: true}))
}

// googleInputs returns the inputs of a Google sign-in with a client the fake records and
// replaces with its own. The inputs take cookies from browser, or none for "".
//
// Parameters:
//   - browser: the browser.
//
// Returns:
//   - *signin.Inputs: the inputs.
func googleInputs(browser string) *signin.Inputs {
	return &signin.Inputs{Text: map[string]string{youtubelogin.FieldBrowser: browser}, Secrets: map[string]secrets.Secret{
		signin.FieldClientID: secrets.New("id"), signin.FieldClientSecret: secrets.New("secret"),
	}}
}

// started takes the first step of a sign-in that started.
//
// Parameters:
//   - t: the test.
//   - flow: the sign-in.
//   - err: the start's failure.
//
// Returns:
//   - signin.Flow: the sign-in.
func started(t *testing.T, flow signin.Flow, err error) signin.Flow {
	t.Helper()

	require.NoError(t, err)

	step, err := flow.Next(t.Context())
	require.NoError(t, err)

	prompt, ok := step.(signin.Prompt)
	require.True(t, ok)
	assert.NotEmpty(t, prompt.Code)

	return flow
}

// TestYouTube covers the fake checking the boards' yt-dlp and browsers. It covers adding sources
// with no account, with cookies and with a Google sign-in against its Google. It covers signing
// in again, and editing with and without a sign-in. It covers reading the client ID and recording
// each call. It also covers a held wait ending with its context, and the failures it is given.
func TestYouTube(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	adder := NewYouTube(t, &source.Connection{Name: "source"})
	kind := accounts.KindYouTube
	none := &signin.Inputs{Text: map[string]string{youtubelogin.FieldBrowser: ""}, Secrets: nil}

	assert.Equal(t, boardYtdlpVersion, adder.Probe(ctx).Ytdlp.Version)

	found, err := adder.Browsers(ctx)
	require.NoError(t, err)
	assert.Equal(t, BoardBrowsers(), found)

	flow, err := adder.begin(ctx, kind, signin.MethodNone, none)
	require.NoError(t, err)

	src, _, err := adder.add(ctx, kind, "", flow)
	require.NoError(t, err)
	assert.Equal(t, "source", src.Name)

	flow, err = adder.begin(ctx, kind, signin.MethodCookies, &signin.Inputs{
		Text: map[string]string{youtubelogin.FieldBrowser: "brave"}, Secrets: nil,
	})
	require.NoError(t, err)

	_, _, err = adder.add(ctx, kind, "", flow)
	require.NoError(t, err)

	flow, err = adder.begin(ctx, kind, signin.MethodGoogle, googleInputs("zen"))

	_, signed, err := adder.add(ctx, kind, "", started(t, flow, err))
	require.NoError(t, err)
	assert.Equal(t, "nick", signed.User)

	flow, err = adder.beginAgain(ctx, "youtube:5", signin.MethodGoogle, &signin.Inputs{Text: nil, Secrets: nil})

	_, err = adder.signInAgain(ctx, "youtube:5", started(t, flow, err))
	require.NoError(t, err)

	_, err = adder.edit(ctx, "youtube:5", "Mine", signin.MethodNone, &signin.Inputs{
		Text: map[string]string{youtubelogin.FieldGoogle: youtubelogin.GoogleOn}, Secrets: nil,
	})
	require.NoError(t, err)

	id, err := adder.Kept(ctx, "youtube:5", signin.FieldClientID)
	require.NoError(t, err)
	assert.Equal(t, BoardClientID, id.Reveal())

	adder.Hold = true

	held, stop := context.WithCancel(ctx)
	stop()

	flow, err = adder.beginAgain(ctx, "youtube:5", signin.MethodGoogle, googleInputs(""))

	_, err = adder.editSignIn(held, "youtube:5", "Mine", started(t, flow, err))
	require.ErrorIs(t, err, context.Canceled)

	adder.Err, adder.StartErr = errTest, errTest

	_, err = adder.Kept(ctx, "youtube:5", signin.FieldClientID)
	require.ErrorIs(t, err, errTest)

	_, err = adder.begin(ctx, kind, signin.MethodGoogle, googleInputs(""))
	require.ErrorIs(t, err, errTest)

	assert.Equal(t, "probe\nanonymous\ncookies brave\nstart id secret\ngoogle zen\nagain youtube:5\nrelink youtube:5\n"+
		"edit youtube:5 Mine Google account\nclient youtube:5\nstart id secret\nedit google youtube:5 Mine\n"+
		"client youtube:5\nstart id secret", adder.Called())
}
