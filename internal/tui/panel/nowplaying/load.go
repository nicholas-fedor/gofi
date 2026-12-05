// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package nowplaying

import (
	"context"
	"errors"
	"fmt"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// lyricsMsg brings a track's lyrics, or why they did not load.
type lyricsMsg struct {
	// err is why the lyrics did not load, or nil.
	err error
	// lyrics are the track's lyrics.
	lyrics catalog.Lyrics
	// entry is the queue entry of the track, so lyrics that land after the track changed are
	// dropped.
	entry uint64
}

// fetch asks for the current track's lyrics while the lyrics page shows and the view holds no
// lyrics of its queue entry. A source without lyrics gives the track none at once, with no request,
// and a track its server no longer has gets none too.
//
// Returns:
//   - tea.Cmd: the fetch, which delivers a lyricsMsg, or nil.
func (s *State) fetch() tea.Cmd {
	if !s.shown || s.page != pageLyrics {
		return nil
	}

	st := s.rt.State()

	item, ok := st.NowPlaying()
	if !ok || st.Current == s.words.entry {
		return nil
	}

	entry := st.Current

	s.words = words{err: nil, entry: entry, lyrics: catalog.Lyrics{}, scroll: 0, loaded: true}

	lyrics := s.lyricsOf(item.Source)
	if lyrics == nil {
		return nil
	}

	s.words.loaded = false

	track := item.Track

	return s.rt.Run(func(ctx context.Context) tea.Msg { return found(ctx, lyrics, &track, entry) })
}

// lyricsOf returns how a source gives its tracks' lyrics.
//
// Parameters:
//   - key: the source's key.
//
// Returns:
//   - func(context.Context, *catalog.Track) (catalog.Lyrics, error): the source's lyrics, or nil
//     for a source gofi does not list, a source without lyrics, and a view that cannot fetch.
func (s *State) lyricsOf(key string) func(context.Context, *catalog.Track) (catalog.Lyrics, error) {
	if s.deps.Sources == nil || s.rt.Run == nil {
		return nil
	}

	src, listed := s.deps.Sources.ByKey(key)
	if !listed {
		return nil
	}

	return src.Lyrics
}

// land takes in the lyrics fetched, unless the view asked for another track's since.
//
// Parameters:
//   - msg: the lyrics, or why they did not load.
func (s *State) land(msg *lyricsMsg) {
	if msg.entry != s.words.entry {
		return
	}

	s.words = words{err: msg.err, entry: msg.entry, lyrics: msg.lyrics, scroll: 0, loaded: true}
}

// found asks a source for a track's lyrics. A track its server no longer has gets none, as a
// track without lyrics does.
//
// Parameters:
//   - ctx: bounds the request.
//   - lyrics: how the source gives its tracks' lyrics.
//   - track: the track.
//   - entry: the track's queue entry.
//
// Returns:
//   - lyricsMsg: the lyrics, or why they did not load.
func found(
	ctx context.Context, lyrics func(context.Context, *catalog.Track) (catalog.Lyrics, error), track *catalog.Track,
	entry uint64,
) lyricsMsg {
	given, err := lyrics(ctx, track)

	switch {
	case errors.Is(err, source.ErrUnknownTrack):
		return lyricsMsg{err: nil, entry: entry, lyrics: catalog.Lyrics{}}
	case err != nil:
		return lyricsMsg{err: fmt.Errorf("load lyrics: %w", err), entry: entry, lyrics: catalog.Lyrics{}}
	default:
		return lyricsMsg{err: nil, entry: entry, lyrics: given}
	}
}
