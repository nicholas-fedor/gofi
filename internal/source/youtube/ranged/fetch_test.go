// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package ranged

import (
	"bytes"
	"io"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/youtubetest"
	"github.com/nicholas-fedor/gofi/e2e/fake/ytdlptest"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/resolve"
)

// renewOutput prints a resolve of the test video whose URL is on server and carries sig={{n}},
// where {{n}} becomes the run's number.
//
// Parameters:
//   - t: the test.
//   - server: the media server.
//   - size: the file's size.
//
// Returns:
//   - string: the output.
func renewOutput(t *testing.T, server *youtubetest.Media, size int) string {
	t.Helper()

	format := youtubetest.ResolvedFormat("webm", size)
	format["url"] = server.Server().URL + "/videoplayback?expire=1&sig={{n}}"

	return youtubetest.ResolveLine(t, format)
}

// TestRangedReaderRenews covers a signed URL that expires while the stream plays. The next range
// gets 410, and the format resolves again with its format ID. The stream reads on from the same
// byte with the fresh URL.
func TestRangedReaderRenews(t *testing.T) {
	t.Parallel()

	data := audioFixture(t, "dash.webm")
	server := youtubetest.NewMedia(t, data)
	yt := ytdlptest.New(t, ytdlptest.Rule{Match: "--format 251", Stdout: renewOutput(t, server, len(data))})

	reader, err := newTestClient(yt, server, testIdle).Open(t.Context(), "dQw4w9WgXcQ", testMedia(server, data, "0"), 0)
	require.NoError(t, err)
	t.Cleanup(func() { _ = reader.Close() })

	got := make([]byte, testChunk, len(data))
	_, err = io.ReadFull(reader, got)
	require.NoError(t, err)

	server.Refuse("0", http.StatusGone)

	rest, err := io.ReadAll(reader)
	require.NoError(t, err)
	assert.True(t, bytes.Equal(data, append(got, rest...)), "every byte once, in order")

	_, sigs := server.Requests()
	assert.Equal(t, []string{"0", "0", "1"}, sigs[:3], "refused, then renewed")
	assert.Len(t, yt.Runs(t), 1)
}

// TestRangedReaderRenewFails covers a renewal that gives another file, and one that YouTube refuses
// again, both of which end the stream with an error.
func TestRangedReaderRenewFails(t *testing.T) {
	t.Parallel()

	data := audioFixture(t, "dash.webm")

	// readThenRefuse opens a stream, reads its first range, then has the server refuse refused.
	readThenRefuse := func(t *testing.T, yt *ytdlptest.Fake, server *youtubetest.Media, refused ...string) *Reader {
		t.Helper()

		reader, err := newTestClient(yt, server, testIdle).Open(t.Context(), "dQw4w9WgXcQ", testMedia(server, data, "0"), 0)
		require.NoError(t, err)
		t.Cleanup(func() { _ = reader.Close() })

		_, err = io.ReadFull(reader, make([]byte, testChunk))
		require.NoError(t, err)

		for _, sig := range refused {
			server.Refuse(sig, http.StatusForbidden)
		}

		return reader
	}

	t.Run("another file", func(t *testing.T) {
		t.Parallel()

		server := youtubetest.NewMedia(t, data)
		yt := ytdlptest.New(t, ytdlptest.Rule{Match: "--format 251", Stdout: renewOutput(t, server, len(data)+1)})
		reader := readThenRefuse(t, yt, server, "0")

		_, err := io.ReadAll(reader)
		require.ErrorIs(t, err, resolve.ErrFormatChanged)
	})

	t.Run("refused again", func(t *testing.T) {
		t.Parallel()

		server := youtubetest.NewMedia(t, data)
		yt := ytdlptest.New(t, ytdlptest.Rule{Match: "--format 251", Stdout: renewOutput(t, server, len(data))})
		reader := readThenRefuse(t, yt, server, "0", "1")

		_, err := io.ReadAll(reader)
		require.ErrorIs(t, err, ErrRefused)
		assert.NotContains(t, err.Error(), "sig=", "the error names no signed URL")
	})
}
