// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package plex

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// TestServerLyrics covers a track's lyrics from the lyrics stream its metadata lists, read as LRC
// text, by its rating key or its file's part key.
//
// A track without a lyrics stream has none and fetches no stream, and a track the server does not
// have is unknown.
func TestServerLyrics(t *testing.T) {
	t.Parallel()

	synced := catalog.Lyrics{Lines: []catalog.LyricLine{
		{Text: "Love, love is a verb", Start: time.Second},
		{Text: "Love is a doing word", Start: 2500 * time.Millisecond},
		{Text: "Teardrop", Start: 4 * time.Second},
	}, Synced: true}

	// tests lists the tracks asked for and what Lyrics returns for each.
	tests := []struct {
		// wantErr is the error Lyrics returns, or nil.
		wantErr error
		// name names the case.
		name string
		// ref and title are the track's.
		ref, title string
		// want is what Lyrics returns.
		want catalog.Lyrics
		// streams is how many streams of lyrics the call fetches.
		streams int
	}{
		{name: "lyrics", ref: "332", title: "Track 3-1-1", want: synced, streams: 1},
		{name: "part key", ref: "/library/parts/330/1/file.flac", title: "Track 3-0-1", want: synced, streams: 1},
		{name: "no lyrics", ref: "331", title: "Track 3-0-2", want: catalog.Lyrics{}},
		{name: "unknown", ref: "3999", title: "Gone", wantErr: source.ErrUnknownTrack},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			server, count, _ := countedServer(t, [2]int{2, 0})

			got, err := server.Lyrics(t.Context(), &catalog.Track{Source: plexKey, Ref: tt.ref, Title: tt.title})
			require.ErrorIs(t, err, tt.wantErr)
			assert.Equal(t, tt.want, got)
			assert.Equal(t, tt.streams, count.calls("/library/streams/330.lrc")+count.calls("/library/streams/332.lrc"))
		})
	}
}

// TestServerLyricsExpired covers lyrics fetched after the server's token changed. The stored
// token is refused, the server's new token is looked up, and the fetch goes on with it.
func TestServerLyricsExpired(t *testing.T) {
	t.Parallel()

	server, _, fake := countedServer(t, [2]int{1, 0})
	fake.Expire()

	got, err := server.Lyrics(t.Context(), &catalog.Track{Source: plexKey, Ref: "330", Title: "Track 3-0-1"})
	require.NoError(t, err)
	assert.True(t, got.Synced)
	assert.Len(t, got.Lines, 3)
}
