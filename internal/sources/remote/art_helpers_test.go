// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package remote

import (
	"net/http"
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
