// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package plex

import (
	"context"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/source/plex/pms"
)

// Lyrics returns the track's lyrics from the lyrics stream its own metadata lists, which holds
// LRC or plain text. A track whose metadata lists no lyrics stream has none.
//
// Parameters:
//   - ctx: bounds the calls, each within the API timeout.
//   - track: the track, whose Ref is its rating key, or its file's part key.
//
// Returns:
//   - catalog.Lyrics: the lyrics, or the zero Lyrics for a track without them.
//   - error: [source.ErrUnknownTrack] for a track the server does not have or a part key's track
//     that does not turn up by its title, or the call failure.
func (s *server) Lyrics(ctx context.Context, track *catalog.Track) (catalog.Lyrics, error) {
	item, err := s.trackMetadata(ctx, track)
	if err != nil {
		return catalog.Lyrics{}, err
	}

	stream, ok := item.LyricStream()
	if !ok {
		return catalog.Lyrics{}, nil
	}

	text, err := withRefresh(ctx, s, func(server *pms.MediaServer) (string, error) {
		callCtx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
		defer cancel()

		return server.LyricsText(callCtx, stream)
	})
	if err != nil {
		return catalog.Lyrics{}, err
	}

	return catalog.ParseLyrics(text), nil
}
