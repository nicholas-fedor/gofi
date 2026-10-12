// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package remote

import (
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/nicholas-fedor/gofi/internal/sources"
)

// fakeCover returns the bytes a fake server sends as the cover of the album with id: the start
// of a PNG file and the ID, so each album's cover differs. The servers never decode it.
//
// Parameters:
//   - id: the album's ID.
//
// Returns:
//   - []byte: the cover.
func fakeCover(id string) []byte {
	return []byte("\x89PNG\r\n\x1a\n" + id)
}

// coverArt answers getCoverArt with the cover of a numbered album at the size asked for, an
// empty image for the album named empty, and the server's not found error for anything else.
//
// Parameters:
//   - w: the response.
//   - query: the request parameters.
func (c subsonicCatalog) coverArt(w http.ResponseWriter, query url.Values) {
	id := query.Get("id")

	if id == "empty" {
		w.Header().Set("Content-Type", "image/png")

		return
	}

	if _, ok := c.number(id, "al", c.albums); !ok || query.Get("size") != strconv.Itoa(sources.ArtSize) {
		subsonicReply(w, "error", map[string]any{"code": 70, "message": "Cover art not found"})

		return
	}

	w.Header().Set("Content-Type", "image/png")
	_, _ = w.Write(fakeCover(id))
}

// primaryImage answers an album's primary image when the request asks for at most [sources.ArtSize] pixels a
// side, and 404 for an item the user does not have.
//
// Parameters:
//   - w: the response.
//   - r: the request.
func (c jellyfinCatalog) primaryImage(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/Items/"), "/Images/Primary")
	number, err := strconv.Atoi(strings.TrimPrefix(id, "j"))
	query := r.URL.Query()

	if err != nil || number < 0 || number >= c.albums || query.Get("maxWidth") != strconv.Itoa(sources.ArtSize) {
		http.NotFound(w, r)

		return
	}

	w.Header().Set("Content-Type", "image/jpeg")
	_, _ = w.Write(fakeCover(id))
}
