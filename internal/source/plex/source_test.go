// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package plex

import (
	"bytes"
	"context"
	"errors"
	"io"
	"testing"
	"time"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/plextest"
	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/plex/pms"
)

// errDown is the failure of a connector that cannot connect to the server.
var errDown = errors.New("down")

// fakeConnector hands out a server with a stale token until refreshed.
type fakeConnector struct {
	// stale is the server before a refresh.
	stale *pms.MediaServer
	// fresh is the server after one.
	fresh *pms.MediaServer
	// current is what Current returns.
	current *pms.MediaServer
	// refreshes counts refreshes.
	refreshes int
	// fail makes every call fail.
	fail bool
}

// Current returns the server in use.
//
// Returns:
//   - *Server: the server.
//   - error: the failure of a connector that cannot connect to the server, when failing.
func (c *fakeConnector) Current(context.Context) (*pms.MediaServer, error) {
	if c.fail {
		return nil, errDown
	}

	if c.current == nil {
		c.current = c.stale
	}

	return c.current, nil
}

// Refresh switches to the fresh server.
//
// Returns:
//   - *Server: the fresh server.
//   - error: the failure of a connector that cannot connect to the server, when failing.
func (c *fakeConnector) Refresh(context.Context) (*pms.MediaServer, error) {
	c.refreshes++
	c.current = c.fresh

	return c.fresh, nil
}

// newTestServer returns a server client against the fake with a token, which the fake refuses
// unless it is the fake's server token.
//
// Parameters:
//   - t: the test.
//   - fake: the fake.
//   - token: the token.
//
// Returns:
//   - *pms.MediaServer: the client.
func newTestServer(t *testing.T, fake *plextest.Fake, token string) *pms.MediaServer {
	t.Helper()

	server, err := pms.NewMediaServer(httpx.NewClient(), fake.URL()+"/", "gofi-client-1", secrets.New(token))
	require.NoError(t, err)

	return server
}

// TestSourceRefreshes covers a stream whose token expired being retried once with a refreshed
// token, then streaming without refreshing again.
func TestSourceRefreshes(t *testing.T) {
	t.Parallel()

	fake := plextest.New(t, 0, [2]int{1, 0})
	conn := &fakeConnector{stale: newTestServer(t, fake, "old"), fresh: newTestServer(t, fake, fake.ServerToken())}
	source := newPlayer(conn)
	ref := "/library/parts/7/1700000000/file.flac"

	for range 2 {
		stream, err := source.Open(t.Context(), ref)
		require.NoError(t, err)

		body, err := io.ReadAll(stream.Body)
		require.NoError(t, err)
		require.NoError(t, stream.Body.Close())
		assert.Equal(t, "fLaC", string(body))
		assert.Equal(t, audio.CodecFLAC, stream.Codec)
	}

	assert.Equal(t, 1, conn.refreshes)

	fake.Move("330")

	_, err := source.Open(t.Context(), "/library/parts/330/1/file.flac")
	require.ErrorIs(t, err, pms.ErrNotFound)

	conn.fail = true
	_, err = source.Open(t.Context(), ref)
	require.ErrorIs(t, err, errDown)
}

// TestSourceResumes covers a stream whose connection drops partway through. The rest of the
// file comes by a range from the next byte, and the whole file plays once in order. The resume
// is logged with the byte it resumed at.
func TestSourceResumes(t *testing.T) {
	t.Parallel()

	var logged bytes.Buffer

	fake := plextest.New(t, 0, [2]int{1, 0})
	source := newPlayer(&fakeConnector{
		stale: newTestServer(t, fake, fake.ServerToken()), fresh: newTestServer(t, fake, fake.ServerToken()),
	})
	ctx := zerolog.New(&logged).WithContext(t.Context())

	stream, err := source.Open(ctx, plextest.DroppingPart)
	require.NoError(t, err)

	got, err := io.ReadAll(stream.Body)
	require.NoError(t, err)
	require.NoError(t, stream.Body.Close())
	assert.Equal(t, plextest.DroppingFile(), got)
	assert.Equal(t, []string{"bytes=10000-"}, fake.Ranges())
	assert.Contains(t, logged.String(), "resumed a stream whose connection ended early")
}

// TestSourceOpenAt covers a track opening partway through by byte ranges of its part. The token
// goes in a header only and is renewed once when it expired. It also covers a format no byte
// range can open partway through being refused.
func TestSourceOpenAt(t *testing.T) {
	t.Parallel()

	fake := plextest.New(t, 0, [2]int{1, 0})
	conn := &fakeConnector{stale: newTestServer(t, fake, "old"), fresh: newTestServer(t, fake, fake.ServerToken())}
	source := newPlayer(conn)

	stream, err := source.OpenAt(t.Context(), plextest.WAVPart, 1500*time.Millisecond)
	require.NoError(t, err)

	t.Cleanup(func() { _ = stream.Body.Close() })

	assert.Equal(t, 1500*time.Millisecond, stream.Start)
	assert.Equal(t, 5*time.Second, stream.Length)
	assert.Equal(t, 1, conn.refreshes)

	assert.Equal(t, []string{"bytes=0-65535", "bytes=1544-5043"}, fake.Ranges())

	_, err = source.OpenAt(t.Context(), plextest.OggPart, time.Second)
	require.ErrorIs(t, err, audio.ErrNotSeekable)
	require.EqualError(t, err, `track is not seekable: the file cannot be opened partway through by byte ranges: "application/octet-stream"`)
}

// TestSourceOpensMovedTrack covers a track listed before its file moved. Its Ref still opens,
// through the track's file as the server lists it now, and still reports with no search by
// title.
func TestSourceOpensMovedTrack(t *testing.T) {
	t.Parallel()

	server, count, fake := countedServer(t, [2]int{1, 0})
	ctx := t.Context()

	tracks, err := server.AlbumTracks(ctx, "320")
	require.NoError(t, err)
	require.NotEmpty(t, tracks)

	fake.Move("330")

	stream, err := server.Source().Open(ctx, tracks[0].Ref)
	require.NoError(t, err)

	body, err := io.ReadAll(stream.Body)
	require.NoError(t, err)
	require.NoError(t, stream.Body.Close())
	assert.Equal(t, "fLaC", string(body))
	assert.Equal(t, audio.CodecFLAC, stream.Codec)

	play := &source.Play{At: reportedAt, Ref: tracks[0].Ref, Title: tracks[0].Title, Position: 0, Length: time.Minute}
	require.NoError(t, server.ReportPlayed(ctx, play))
	assert.Zero(t, count.calls("/hubs/search"), "a listed track reports by its own key")
}

// TestSourceOpensPartKey covers a Ref saved as the file's part key, as Plex tracks were listed
// before. It opens that file, and reports find the track by its title and file.
func TestSourceOpensPartKey(t *testing.T) {
	t.Parallel()

	server, count, _ := countedServer(t, [2]int{1, 0})
	ctx := t.Context()
	ref := "/library/parts/330/1/file.flac"

	stream, err := server.Source().Open(ctx, ref)
	require.NoError(t, err)
	require.NoError(t, stream.Body.Close())
	assert.Equal(t, audio.CodecFLAC, stream.Codec)

	play := &source.Play{At: reportedAt, Ref: ref, Title: "Track 3-0-1", Position: 0, Length: time.Minute}
	require.NoError(t, server.ReportPlayed(ctx, play))
	assert.Equal(t, 2, count.calls("/hubs/search"), "one search for each music library")
	assert.Equal(t, []string{"identifier=com.plexapp.plugins.library&key=330"}, count.sent("/:/scrobble"))
}
