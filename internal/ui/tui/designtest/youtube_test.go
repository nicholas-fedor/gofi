// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package designtest

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube/browsers"
)

// TestYouTube covers the fake finding the boards' yt-dlp and browsers, starting sign-ins against
// its Google, adding and editing the source it holds, reading the client ID, recording each
// call, a held wait ending with its context, and the failures it is given.
func TestYouTube(t *testing.T) {
	t.Parallel()

	adder := NewYouTube(t, "source")

	assert.Equal(t, BoardYtdlpVersion, adder.ProbeYouTube(t.Context()).Ytdlp.Version)

	found, err := adder.FoundBrowsers(t.Context())
	require.NoError(t, err)
	assert.Equal(t, BoardBrowsers(), found)
	assert.Equal(t, "brave", found[0].Browser)

	src, err := adder.AddYouTube(t.Context())
	require.NoError(t, err)
	assert.Equal(t, "source", src)

	_, err = adder.AddYouTubeCookies(t.Context(), browsers.Cookies{Browser: "brave", Profile: ""})
	require.NoError(t, err)

	link, err := adder.StartYouTube(t.Context(), secrets.New("id"), secrets.New("secret"))
	require.NoError(t, err)
	assert.NotEmpty(t, link.Code())

	_, err = adder.StartYouTubeAgain(t.Context(), "youtube:5")
	require.NoError(t, err)

	cookies := &browsers.Cookies{Browser: "zen", Profile: ""}

	_, err = adder.AddYouTubeGoogle(t.Context(), link, cookies)
	require.NoError(t, err)

	_, err = adder.RelinkYouTube(t.Context(), "youtube:5", link)
	require.NoError(t, err)

	_, err = adder.EditYouTube(t.Context(), "youtube:5", "Mine", youtube.Login{Cookies: nil, Channel: "", Google: true})
	require.NoError(t, err)

	id, err := adder.YouTubeClient(t.Context(), "youtube:5")
	require.NoError(t, err)
	assert.Equal(t, BoardClientID, id.Reveal())

	adder.Hold = true

	held, stop := context.WithCancel(t.Context())
	stop()

	_, err = adder.EditYouTubeGoogle(held, "youtube:5", "Mine", link, nil)
	require.ErrorIs(t, err, context.Canceled)

	adder.Err, adder.StartErr = errTest, errTest

	_, err = adder.YouTubeClient(t.Context(), "youtube:5")
	require.ErrorIs(t, err, errTest)

	_, err = adder.StartYouTube(t.Context(), secrets.New("id"), secrets.New("secret"))
	require.ErrorIs(t, err, errTest)

	assert.Equal(t, "probe\nanonymous\ncookies brave\nstart id secret\nagain youtube:5\ngoogle zen\nrelink youtube:5\n"+
		"edit youtube:5 Mine Google account\nclient youtube:5\nedit google youtube:5 Mine\nclient youtube:5\nstart id secret",
		adder.Called())
}
