// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package nowplaying

import (
	"context"
	"errors"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// errLyrics is the failure of a server that does not give a track's lyrics.
var errLyrics = errors.New("lyrics refused")

// sourcesOf finds the connections of a test, by key.
type sourcesOf map[string]source.Connection

// The fake takes the place of the source list.
var _ Sources = sourcesOf(nil)

// ByKey returns the connection with a key.
//
// Parameters:
//   - key: the source's key.
//
// Returns:
//   - source.Connection: the connection.
//   - bool: false when no source has the key.
func (s sourcesOf) ByKey(key string) (source.Connection, bool) {
	conn, ok := s[key]

	return conn, ok
}

// lyricsPart returns the Now playing view over st, on its lyrics page, and its fetches run at once
// under the test's context. The current track's source gives its lyrics through give, and asked
// counts the fetches.
//
// Parameters:
//   - t: the test.
//   - st: the playback state.
//   - give: gives the lyrics.
//   - asked: the count of the fetches.
//
// Returns:
//   - *State: the view.
func lyricsPart(
	t *testing.T, st *playback.State, give func(context.Context, *catalog.Track) (catalog.Lyrics, error),
	asked *int,
) *State {
	t.Helper()

	item, ok := st.NowPlaying()
	require.True(t, ok)

	conn := source.Connection{Key: item.Source, Lyrics: nil}
	if give != nil {
		conn.Lyrics = func(ctx context.Context, track *catalog.Track) (catalog.Lyrics, error) {
			*asked++

			return give(ctx, track)
		}
	}

	s := New(&view.Runtime{
		Ctx: t.Context(), Player: nil, Lineup: nil, Favorites: nil, Call: nil, Load: nil, Gone: nil, Now: nil,
		Run: func(fn func(ctx context.Context) tea.Msg) tea.Cmd {
			return func() tea.Msg { return fn(t.Context()) }
		},
		State: func() *playback.State { return st },
	}, Deps{Reports: nil, ServiceName: serviceName, SourceName: boardSource, Sources: sourcesOf{item.Source: conn}})

	s.Show()

	return s
}

// settle hands the view each message its commands deliver, until none is left.
//
// Parameters:
//   - s: the view.
//   - cmd: the first command, or nil.
func settle(s *State, cmd tea.Cmd) {
	for cmd != nil {
		msg := cmd()
		if msg == nil {
			return
		}

		cmd, _ = s.Update(msg)
	}
}

// TestShowFetches covers the view opening on the lyrics page it closed on, after another track became
// current. It fetches that track's lyrics.
func TestShowFetches(t *testing.T) {
	t.Parallel()

	st := designtest.NowPlayingState()
	asked := 0
	s := lyricsPart(t, &st, func(context.Context, *catalog.Track) (catalog.Lyrics, error) {
		return designtest.BoardLyrics(), nil
	}, &asked)

	cmd, _ := s.Key(keymap.ViewToggle, "")
	settle(s, cmd)
	require.Equal(t, 1, asked)

	s.Close()
	assert.Nil(t, s.Show(), "the lyrics of the current track are there")

	s.Close()

	st.Current = st.UpNext()[0].ID

	settle(s, s.Show())
	assert.Equal(t, 2, asked)
}

// TestFetch covers the lyrics' fetch:
//   - it waits for the lyrics page and does not start on the details page.
//   - the page fetches once per track, and more snapshots of the same track start no fetch.
//   - a new current track is asked for at its first snapshot.
//   - lyrics that land after the track changed are dropped.
func TestFetch(t *testing.T) {
	t.Parallel()

	st := designtest.NowPlayingState()
	asked := 0
	s := lyricsPart(t, &st, func(context.Context, *catalog.Track) (catalog.Lyrics, error) {
		return designtest.BoardLyrics(), nil
	}, &asked)

	cmd, ok := s.Update(view.PlaybackMsg{State: &st})
	require.True(t, ok)
	assert.Nil(t, cmd, "the details page asks for no lyrics")

	cmd, ok = s.Key(keymap.ViewToggle, "")
	require.True(t, ok)
	require.NotNil(t, cmd)
	assert.False(t, s.words.loaded, "the page reads loading until the lyrics land")

	settle(s, cmd)
	assert.True(t, s.words.loaded)
	assert.Equal(t, designtest.BoardLyrics(), s.words.lyrics)
	assert.Equal(t, 1, asked)

	cmd, _ = s.Update(view.PlaybackMsg{State: &st})
	assert.Nil(t, cmd, "a snapshot of the same track asks nothing")

	stale := s.words.entry
	next := st
	next.Current = st.Queue[st.Index()+1].ID

	cmd, _ = s.Update(view.PlaybackMsg{State: &next})
	assert.Nil(t, cmd, "the runtime still reads the old snapshot")

	st.Current = next.Current
	cmd, _ = s.Update(view.PlaybackMsg{State: &st})
	require.NotNil(t, cmd, "a new current track is asked for")

	s.land(&lyricsMsg{err: nil, entry: stale, lyrics: designtest.BoardLyrics()})
	assert.False(t, s.words.loaded, "the old track's lyrics are dropped")

	settle(s, cmd)
	assert.Equal(t, 2, asked)
}

// TestFetchOutcomes covers what the page has after a fetch:
//   - a source without lyrics gives none at once.
//   - a track its server no longer has gets none.
//   - a failure is kept to show.
func TestFetchOutcomes(t *testing.T) {
	t.Parallel()

	// tests lists each source's answer with what the page then has.
	tests := []struct {
		// give answers the fetch, or is nil for a source without lyrics.
		give func(context.Context, *catalog.Track) (catalog.Lyrics, error)
		// wantErr is the failure kept, or nil.
		wantErr error
		// name names the case.
		name string
		// asks is how many fetches the source receives.
		asks int
	}{
		{name: "no lyrics capability", give: nil, wantErr: nil, asks: 0},
		{
			name: "unknown track", wantErr: nil, asks: 1,
			give: func(context.Context, *catalog.Track) (catalog.Lyrics, error) {
				return catalog.Lyrics{}, source.ErrUnknownTrack
			},
		},
		{
			name: "failure", wantErr: errLyrics, asks: 1,
			give: func(context.Context, *catalog.Track) (catalog.Lyrics, error) {
				return catalog.Lyrics{}, errLyrics
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			st := designtest.NowPlayingState()
			asked := 0
			s := lyricsPart(t, &st, tt.give, &asked)

			cmd, _ := s.Key(keymap.ViewToggle, "")
			settle(s, cmd)

			assert.True(t, s.words.loaded)
			assert.Empty(t, s.words.lyrics.Lines)
			assert.Equal(t, tt.asks, asked)

			if tt.wantErr == nil {
				assert.NoError(t, s.words.err)
			} else {
				assert.ErrorIs(t, s.words.err, tt.wantErr)
			}
		})
	}
}

// TestFetchNothingPlaying covers the lyrics page with nothing playing, which asks for nothing.
func TestFetchNothingPlaying(t *testing.T) {
	t.Parallel()

	st := designtest.NowPlayingState()
	asked := 0
	s := lyricsPart(t, &st, func(context.Context, *catalog.Track) (catalog.Lyrics, error) {
		return designtest.BoardLyrics(), nil
	}, &asked)

	st.Current = 0

	cmd, _ := s.Key(keymap.ViewToggle, "")
	assert.Nil(t, cmd)
	assert.Zero(t, asked)
}
