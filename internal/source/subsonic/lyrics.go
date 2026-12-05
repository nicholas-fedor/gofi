// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package subsonic

import (
	"context"
	"time"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/subsonic/api"
)

// songLyrics names the OpenSubsonic extension that serves a song's structured lyrics by its ID.
const songLyrics = "songLyrics"

// Lyrics returns a song's lyrics. A server with the songLyrics extension sends them by the song's
// ID through getLyricsBySongId, and the first synced set is taken, or else the first set. Any
// other server is asked through getLyrics for the plain lyrics it finds by the track's artist and
// title, which cannot tell of a song the server does not have.
//
// Parameters:
//   - ctx: bounds the calls, together within the API timeout.
//   - track: the track, whose Ref is the song ID.
//
// Returns:
//   - catalog.Lyrics: the lyrics, or the zero Lyrics for a song without them.
//   - error: [source.ErrUnknownTrack] from a server with the songLyrics extension, or the call
//     failure.
func (s *server) Lyrics(ctx context.Context, track *catalog.Track) (catalog.Lyrics, error) {
	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	structured, err := s.extensions.has(ctx, songLyrics)
	if err != nil {
		return catalog.Lyrics{}, err
	}

	if !structured {
		text, plainErr := s.client.PlainLyrics(ctx, track.Artist, track.Title)
		if plainErr != nil {
			return catalog.Lyrics{}, plainErr
		}

		return catalog.ParseLyrics(text), nil
	}

	sets, err := s.client.Lyrics(ctx, track.Ref)
	if err != nil {
		return catalog.Lyrics{}, source.UnknownTrack(err, api.ErrNotFound)
	}

	return chosenLyrics(sets), nil
}

// chosenLyrics returns the set of a song's lyrics gofi shows: the first synced set, or else the
// first set.
//
// Parameters:
//   - sets: the song's sets of lyrics, as the server sends them.
//
// Returns:
//   - catalog.Lyrics: the set's lines, synced ones moved by the set's offset, or the zero Lyrics
//     when there is no set.
func chosenLyrics(sets []api.StructuredLyrics) catalog.Lyrics {
	if len(sets) == 0 {
		return catalog.Lyrics{Lines: nil, Synced: false}
	}

	chosen := sets[0]

	for _, set := range sets {
		if set.Synced {
			chosen = set

			break
		}
	}

	lines := make([]catalog.LyricLine, 0, len(chosen.Line))

	for _, line := range chosen.Line {
		start := time.Duration(0)
		if chosen.Synced {
			start = line.At()
		}

		lines = append(lines, catalog.LyricLine{Text: line.Value, Start: start})
	}

	if len(lines) == 0 {
		return catalog.Lyrics{Lines: nil, Synced: false}
	}

	lyrics := catalog.Lyrics{Lines: lines, Synced: chosen.Synced}

	return lyrics.Shifted(chosen.Shift())
}
