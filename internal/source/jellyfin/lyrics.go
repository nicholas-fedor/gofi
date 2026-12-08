// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package jellyfin

import (
	"context"
	"errors"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/jellyfin/api"
)

// Lyrics returns the item's lyrics, synced when the server says when each line is sung. The
// server's offset moves the lines, earlier for a positive offset, as in the LRC files it reads.
//
// Parameters:
//   - ctx: bounds the calls, together within the API timeout.
//   - track: the track, whose Ref is the item ID.
//
// Returns:
//   - catalog.Lyrics: the lyrics, or the zero Lyrics for an item without them.
//   - error: [source.ErrUnknownTrack], or the call failure.
func (s *server) Lyrics(ctx context.Context, track *catalog.Track) (catalog.Lyrics, error) {
	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	found, err := s.client.Lyrics(ctx, track.Ref)

	switch {
	case errors.Is(err, api.ErrNotFound):
		// The server sends the same response for an item without lyrics as for an item it does not
		// have. The item's user data tells the two apart.
		_, err = s.client.UserData(ctx, s.userID, track.Ref)
		if err != nil {
			return catalog.Lyrics{}, source.UnknownTrack(err, api.ErrNotFound)
		}

		return catalog.Lyrics{}, nil
	case err != nil:
		return catalog.Lyrics{}, err
	default:
		return itemLyrics(&found), nil
	}
}

// itemLyrics turns an item's lyrics into the lyrics gofi shows. They are synced when every line
// says when it is sung and the server does not say they are not synced.
//
// Parameters:
//   - found: the lyrics, as the server sends them.
//
// Returns:
//   - catalog.Lyrics: the lyrics, or the zero Lyrics when they have no lines.
func itemLyrics(found *api.Lyrics) catalog.Lyrics {
	if len(found.Lyrics) == 0 {
		return catalog.Lyrics{Lines: nil, Synced: false}
	}

	synced := found.Metadata.IsSynced == nil || *found.Metadata.IsSynced
	lines := make([]catalog.LyricLine, 0, len(found.Lyrics))

	for _, line := range found.Lyrics {
		at, timed := line.At()

		synced = synced && timed

		lines = append(lines, catalog.LyricLine{Text: line.Text, Start: at})
	}

	if !synced {
		for i := range lines {
			lines[i].Start = 0
		}
	}

	lyrics := catalog.Lyrics{Lines: lines, Synced: synced}

	return lyrics.Shifted(found.Metadata.Shift())
}
