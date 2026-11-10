// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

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

// TestRangedReaderRenews covers a signed URL that expires while the stream plays. The next range
// gets 410, and the format resolves again with its format ID. The stream reads on from the same
// byte with the fresh URL.
func TestRangedReaderRenews(t *testing.T) {
	t.Parallel()

	data := audioFixture(t, "dash.webm")
	server := youtubetest.NewMedia(t, data)
	yt := ytdlptest.New(t, ytdlptest.Rule{Match: "--format 251", Stdout: youtubetest.ResolveOutput(t, "webm", len(data))})
	src := newTestSource(t, yt, server)

	reader := newRangedReader(t.Context(), src, "dQw4w9WgXcQ", testMedia(data, "0"), 0)
	t.Cleanup(func() { _ = reader.Close() })

	got := make([]byte, testChunk, len(data))
	_, err := io.ReadFull(reader, got)
	require.NoError(t, err)

	server.Refuse("0", http.StatusGone)

	rest, err := io.ReadAll(reader)
	require.NoError(t, err)
	assert.True(t, bytes.Equal(data, append(got, rest...)), "every byte once, in order")

	_, sigs := server.Requests()
	assert.Equal(t, []string{"0", "0", "1"}, sigs[:3], "refused, then renewed")
	assert.Len(t, yt.Runs(t), 1)
}

// TestRangedReaderRenewFails covers a renewal that gives another file, and one that YouTube
// refuses again, both of which end the stream with an error.
func TestRangedReaderRenewFails(t *testing.T) {
	t.Parallel()

	data := audioFixture(t, "dash.webm")

	t.Run("another file", func(t *testing.T) {
		t.Parallel()

		server := youtubetest.NewMedia(t, data)
		server.Refuse("0", http.StatusForbidden)

		yt := ytdlptest.New(t, ytdlptest.Rule{Match: "--format 251", Stdout: youtubetest.ResolveOutput(t, "webm", len(data)+1)})
		reader := newRangedReader(t.Context(), newTestSource(t, yt, server), "dQw4w9WgXcQ", testMedia(data, "0"), 0)
		t.Cleanup(func() { _ = reader.Close() })

		_, err := io.ReadAll(reader)
		require.ErrorIs(t, err, resolve.ErrFormatChanged)
	})

	t.Run("refused again", func(t *testing.T) {
		t.Parallel()

		server := youtubetest.NewMedia(t, data)
		server.Refuse("0", http.StatusForbidden)
		server.Refuse("1", http.StatusForbidden)

		yt := ytdlptest.New(t, ytdlptest.Rule{Match: "--format 251", Stdout: youtubetest.ResolveOutput(t, "webm", len(data))})
		reader := newRangedReader(t.Context(), newTestSource(t, yt, server), "dQw4w9WgXcQ", testMedia(data, "0"), 0)
		t.Cleanup(func() { _ = reader.Close() })

		_, err := io.ReadAll(reader)
		require.ErrorIs(t, err, ErrRefused)
		assert.NotContains(t, err.Error(), "sig=", "the error names no signed URL")
	})
}
