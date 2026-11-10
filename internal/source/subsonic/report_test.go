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

	"github.com/nicholas-fedor/gofi/e2e/fake/subsonictest"
	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/subsonic/api"
)

// TestServerArt covers an album's cover through getCoverArt at [source.ArtSize] pixels. The
// cover is read whole so it outlives the call's timeout. The server's not found error and an
// empty image count as no cover art.
func TestServerArt(t *testing.T) {
	t.Parallel()

	server, count := connected(t, subsonictest.Catalog{Albums: 2})

	checkArt(t, server, []artCase{
		{album: "al1", want: subsonictest.CatalogCover("al1"), wantType: "image/png"},
		{album: "al9", wantErr: api.ErrNotFound, noArt: true},
		{album: "empty", wantErr: httpx.ErrEmptyImage, noArt: true},
	})
	assert.Equal(t, 3, count.calls("/rest/getCoverArt"))
}

// TestServerReports covers a Subsonic server's play reports. Now playing goes as a scrobble
// that is no submission. A play goes as a submission at the time the play started. A stop sends
// nothing, and a song the server does not have is unknown.
func TestServerReports(t *testing.T) {
	t.Parallel()

	server, count := connected(t, subsonictest.Catalog{Albums: 2})
	ctx := t.Context()
	play := &source.Play{At: reportedAt, Ref: "s1-2", Title: "Song 1-2", Position: time.Minute, Length: time.Minute}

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

	missing := &source.Play{At: reportedAt, Ref: "s9-1", Title: "", Position: 0, Length: 0}
	require.ErrorIs(t, server.ReportPlayed(ctx, missing), source.ErrUnknownTrack)
	require.ErrorIs(t, server.ReportPlaying(ctx, missing), api.ErrNotFound)
}

// TestReportsSignIn covers a server's play reports failing. A refused credential matches
// [source.ErrSignIn], and an unknown track does not. A report that works stays nil.
func TestReportsSignIn(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	play := &source.Play{At: reportedAt, Ref: "s0-1", Title: "Song 0-1", Position: 0, Length: 0}

	refused, _ := connectedWithKey(t, subsonictest.Catalog{Albums: 1}, "wrong")

	for name, report := range map[string]func() error{
		"playing": func() error { return refused.ReportPlaying(ctx, play) },
		"played":  func() error { return refused.ReportPlayed(ctx, play) },
	} {
		require.ErrorIs(t, report(), source.ErrSignIn, name)
	}

	require.NoError(t, refused.ReportStopped(ctx, play))

	working, _ := connected(t, subsonictest.Catalog{Albums: 1})

	err := working.ReportPlayed(ctx, &source.Play{
		At: reportedAt, Ref: "s4-1", Title: "", Position: 0,
		Length: 0,
	})
	require.ErrorIs(t, err, source.ErrUnknownTrack)
	require.NotErrorIs(t, err, source.ErrSignIn, "an unknown track needs no new sign-in")
	require.NoError(t, working.ReportPlayed(ctx, play))
}

// TestCover covers turning a cover art download into a cover. It covers the image, and a
// missing item or an empty image as no cover art. Any other failure passes through as it is.
func TestCover(t *testing.T) {
	t.Parallel()

	body, mediaType, err := cover(httpx.Image{Type: "image/webp", Data: []byte("RIFF")}, nil)
	require.NoError(t, err)
	assert.Equal(t, "image/webp", mediaType)

	data, err := io.ReadAll(body)
	require.NoError(t, err)
	assert.Equal(t, "RIFF", string(data))

	for _, failure := range []error{api.ErrNotFound, httpx.ErrEmptyImage} {
		_, _, err = cover(httpx.Image{Type: "", Data: nil}, failure)
		require.ErrorIs(t, err, source.ErrNoArt, failure.Error())
		require.ErrorIs(t, err, failure)
	}

	_, _, err = cover(httpx.Image{Type: "", Data: nil}, httpx.ErrNotImage)
	require.ErrorIs(t, err, httpx.ErrNotImage)
	require.NotErrorIs(t, err, source.ErrNoArt, "a page in place of an image is worth asking for again")
}
