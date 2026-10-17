// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package subsonic

import (
	"io"
	"net/url"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/sources"
)

// TestServerArt covers an album's cover through getCoverArt at [sources.ArtSize] pixels, read whole so it
// outlives the call's timeout, and the server's not found error and an empty image as no
// cover art.
func TestServerArt(t *testing.T) {
	t.Parallel()

	server, count := connected(t, fakeCatalog{albums: 2})

	checkArt(t, server, []artCase{
		{album: "al1", want: fakeCover("al1"), wantType: "image/png"},
		{album: "al9", wantErr: ErrNotFound, noArt: true},
		{album: "empty", wantErr: httpx.ErrEmptyImage, noArt: true},
	})
	assert.Equal(t, 3, count.calls("/rest/getCoverArt"))
}

// TestServerReports covers a Subsonic server's play reports: now playing as a scrobble that
// is no submission, a play as a submission at the time the play started, nothing for a stop,
// and a song the server does not have as unknown.
func TestServerReports(t *testing.T) {
	t.Parallel()

	server, count := connected(t, fakeCatalog{albums: 2})
	ctx := t.Context()
	play := &sources.Play{At: reportedAt, Ref: "s1-2", Title: "Song 1-2", Position: time.Minute, Length: time.Minute}

	require.NoError(t, server.ReportPlaying(ctx, play))
	require.NoError(t, server.ReportPlayed(ctx, play))
	require.NoError(t, server.ReportStopped(ctx, play))

	sent := count.sent("/rest/scrobble")
	require.Len(t, sent, 2, "a stop sends nothing")

	playing, err := url.ParseQuery(sent[0])
	require.NoError(t, err)
	assert.Equal(t, "s1-2", playing.Get("id"))
	assert.Equal(t, "false", playing.Get("submission"))
	assert.False(t, playing.Has("time"))

	played, err := url.ParseQuery(sent[1])
	require.NoError(t, err)
	assert.Equal(t, "true", played.Get("submission"))
	assert.Equal(t, "1791633600000", played.Get("time"), "the play keeps the time it started")

	missing := &sources.Play{At: reportedAt, Ref: "s9-1", Title: "", Position: 0, Length: 0}
	require.ErrorIs(t, server.ReportPlayed(ctx, missing), sources.ErrUnknownTrack)
	require.ErrorIs(t, server.ReportPlaying(ctx, missing), ErrNotFound)
}

// TestReportsSignIn covers a server's play reports failing: a refused credential matches
// [sources.ErrSignIn], an unknown track does not, and a report that works stays nil.
func TestReportsSignIn(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	play := &sources.Play{At: reportedAt, Ref: "s0-1", Title: "Song 0-1", Position: 0, Length: 0}

	refused, _ := connectedWithKey(t, fakeCatalog{albums: 1}, "wrong")

	for name, report := range map[string]func() error{
		"playing": func() error { return refused.ReportPlaying(ctx, play) },
		"played":  func() error { return refused.ReportPlayed(ctx, play) },
	} {
		require.ErrorIs(t, report(), sources.ErrSignIn, name)
	}

	require.NoError(t, refused.ReportStopped(ctx, play))

	working, _ := connected(t, fakeCatalog{albums: 1})

	err := working.ReportPlayed(ctx, &sources.Play{
		At: reportedAt, Ref: "s4-1", Title: "", Position: 0,
		Length: 0,
	})
	require.ErrorIs(t, err, sources.ErrUnknownTrack)
	require.NotErrorIs(t, err, sources.ErrSignIn, "an unknown track needs no new sign-in")
	require.NoError(t, working.ReportPlayed(ctx, play))
}

// TestCover covers turning a cover art download into a cover: the image, a missing item or an
// empty image as no cover art, and any other failure passed through as it is.
func TestCover(t *testing.T) {
	t.Parallel()

	body, mediaType, err := cover(httpx.Image{Type: "image/webp", Data: []byte("RIFF")}, nil)
	require.NoError(t, err)
	assert.Equal(t, "image/webp", mediaType)

	data, err := io.ReadAll(body)
	require.NoError(t, err)
	assert.Equal(t, "RIFF", string(data))

	for _, failure := range []error{ErrNotFound, httpx.ErrEmptyImage} {
		_, _, err = cover(httpx.Image{Type: "", Data: nil}, failure)
		require.ErrorIs(t, err, sources.ErrNoArt, failure.Error())
		require.ErrorIs(t, err, failure)
	}

	_, _, err = cover(httpx.Image{Type: "", Data: nil}, httpx.ErrNotImage)
	require.ErrorIs(t, err, httpx.ErrNotImage)
	require.NotErrorIs(t, err, sources.ErrNoArt, "a page in place of an image is worth asking for again")
}
