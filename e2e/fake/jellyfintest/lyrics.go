// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package jellyfintest

import (
	"net/http"
	"strings"
	"time"
)

// The lyrics of the catalog's tracks. The first track of each album has synced lyrics, and the
// second has none.
const (
	// CatalogLyricsOffset is how much earlier the catalog's lyrics are sung than their lines say.
	CatalogLyricsOffset = 250 * time.Millisecond
	// lyricsTrack ends the ID of each track with lyrics.
	lyricsTrack = "-1"
)

// CatalogLyrics returns the lines of the lyrics of a track with lyrics, the same for every such
// track. The server says they are sung 1, 4 and 9.5 seconds in, before [CatalogLyricsOffset]
// moves them.
//
// Returns:
//   - []string: the lines.
func CatalogLyrics() []string {
	return []string{"Sweet dreams are made of this", "", "Who am I to disagree"}
}

// lyrics answers the lyrics of a track with lyrics as Jellyfin's LyricDto, in ticks, with the
// offset the catalog's lyrics have. It answers 404 for a track without lyrics and for an item the
// user does not have, as Jellyfin does.
//
// Parameters:
//   - resp: the response.
//   - req: the request.
func (c Catalog) lyrics(resp http.ResponseWriter, req *http.Request) {
	id := strings.TrimSuffix(strings.TrimPrefix(req.URL.Path, "/Audio/"), "/Lyrics")

	if _, ok := c.trackAlbum(id); !ok || !strings.HasSuffix(id, lyricsTrack) {
		http.NotFound(resp, req)

		return
	}

	starts := []time.Duration{time.Second, 4 * time.Second, 9500 * time.Millisecond}
	lines := make([]map[string]any, 0, len(starts))

	for i, words := range CatalogLyrics() {
		lines = append(lines, map[string]any{"Text": words, "Start": int64(starts[i] / catalogTick)})
	}

	writeJSON(resp, map[string]any{
		"Metadata": map[string]any{"IsSynced": true, "Offset": int64(CatalogLyricsOffset / catalogTick)},
		"Lyrics":   lines,
	})
}
