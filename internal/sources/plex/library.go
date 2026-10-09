// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package plex

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Metadata is one item of a music library: an artist, an album or a track. Each type fills in
// the fields that apply to it. An album's ParentTitle is its artist. A track's ParentTitle is
// its album and its GrandparentTitle is the album's artist.
type Metadata struct {
	// RatingKey identifies the item.
	RatingKey flexString `json:"ratingKey"`
	// Type is the item type: [ItemArtist], [ItemAlbum] or [ItemTrack].
	Type string `json:"type"`
	// Title is an artist's name, or an album's or track's title.
	Title string `json:"title"`
	// ParentTitle is an album's artist, or a track's album.
	ParentTitle string `json:"parentTitle"`
	// GrandparentTitle is a track's album artist.
	GrandparentTitle string `json:"grandparentTitle"`
	// OriginalTitle is a track's artist when it differs from the album artist.
	OriginalTitle string `json:"originalTitle"`
	// Media lists a track's files.
	Media []Media `json:"Media"` //nolint:tagliatelle // The Plex wire format capitalizes it.
	// Duration is the length in milliseconds.
	Duration int64 `json:"duration"`
	// AddedAt is when the server added the item, in epoch seconds.
	AddedAt int64 `json:"addedAt"`
	// LeafCount is the number of tracks of an album or an artist.
	LeafCount int `json:"leafCount"`
	// Index is a track's number.
	Index int `json:"index"`
	// ParentIndex is a track's disc number.
	ParentIndex int `json:"parentIndex"`
	// Year is the item's own release year, or 0.
	Year int `json:"year"`
	// ParentYear is a track's album's release year, or 0.
	ParentYear int `json:"parentYear"`
}

// listing is the wrapper around a response that lists items.
type listing struct {
	// MediaContainer holds the response.
	MediaContainer listingBody `json:"MediaContainer"` //nolint:tagliatelle // The Plex wire format capitalizes it.
}

// listingBody is the body of a response that lists items, which may be one page of them. Plex
// may hoist a field that every item shares onto the body instead of repeating it, such as the
// album of an album's tracks, and may list artists and albums as directories.
type listingBody struct {
	// ParentTitle is every item's parent title, when hoisted.
	ParentTitle string `json:"parentTitle"`
	// GrandparentTitle is every item's grandparent title, when hoisted.
	GrandparentTitle string `json:"grandparentTitle"`
	// Metadata lists items.
	Metadata []Metadata `json:"Metadata"` //nolint:tagliatelle // The Plex wire format capitalizes it.
	// Directory lists items sent as directories.
	Directory []Metadata `json:"Directory"` //nolint:tagliatelle // The Plex wire format capitalizes it.
	// ParentYear is every item's parent year, when hoisted.
	ParentYear int `json:"parentYear"`
	// ParentIndex is every item's parent index, when hoisted.
	ParentIndex int `json:"parentIndex"`
	// TotalSize is the number of items across all pages.
	TotalSize int `json:"totalSize"`
}

// Library item types and queries.
const (
	// ItemArtist is the type of artists.
	ItemArtist = "artist"
	// ItemAlbum is the type of albums.
	ItemAlbum = "album"
	// ItemTrack is the type of tracks.
	ItemTrack = "track"
	// albumType is the item type of albums in a library query.
	albumType = "9"
	// newestFirst sorts a listing by when the server added each item, newest first.
	newestFirst = "addedAt:desc"
)

var (
	// ErrBadKey is returned for a library or item key that is not all digits, as Plex's keys are.
	ErrBadKey = errors.New("not a Plex key")
	// ErrBadPage is returned for a page that starts before the first item or holds none.
	ErrBadPage = errors.New("not a valid page")
)

// Albums returns one page of a music library's albums, newest first.
//
// Parameters:
//   - ctx: bounds the call.
//   - sectionKey: the library's key.
//   - start: how many albums to skip.
//   - size: the most albums to return, at least 1.
//
// Returns:
//   - []Metadata: the albums, none past the end.
//   - int: the number of albums in the library.
//   - error: [ErrBadKey] or [ErrBadPage] before any request, or the call failure.
func (s *Server) Albums(ctx context.Context, sectionKey string, start, size int) ([]Metadata, int, error) {
	err := checkKey(sectionKey)
	if err != nil {
		return nil, 0, err
	}

	if start < 0 || size < 1 {
		return nil, 0, fmt.Errorf("%d albums from %d: %w", size, start, ErrBadPage)
	}

	target := s.base.JoinPath("library", "sections", sectionKey, "all")

	target.RawQuery = url.Values{
		"type":                   {albumType},
		"sort":                   {newestFirst},
		"X-Plex-Container-Start": {strconv.Itoa(start)},
		"X-Plex-Container-Size":  {strconv.Itoa(size)},
	}.Encode()

	var result listing

	err = getJSON(ctx, s.http, s.id, http.MethodGet, target, s.token, &result)
	if err != nil {
		return nil, 0, err
	}

	albums := result.MediaContainer.items()

	// A server that ignores the paging sends more than asked for, so the page is cut to size.
	return albums[:min(len(albums), size)], result.MediaContainer.TotalSize, nil
}

// Children returns an item's children: an artist's albums, or an album's tracks in order.
//
// Parameters:
//   - ctx: bounds the call.
//   - ratingKey: the artist's or album's rating key.
//
// Returns:
//   - []Metadata: the children.
//   - error: [ErrBadKey] before any request, [ErrNotFound] for an item the server does not
//     have, or the call failure.
func (s *Server) Children(ctx context.Context, ratingKey string) ([]Metadata, error) {
	err := checkKey(ratingKey)
	if err != nil {
		return nil, err
	}

	var result listing

	target := s.base.JoinPath("library", "metadata", ratingKey, "children")

	err = getJSON(ctx, s.http, s.id, http.MethodGet, target, s.token, &result)
	if err != nil {
		return nil, err
	}

	return result.MediaContainer.items(), nil
}

// Added returns when the server added the item.
//
// Returns:
//   - [time.Time]: the time, or the zero time when the server did not say.
func (m *Metadata) Added() time.Time {
	if m.AddedAt == 0 {
		return time.Time{}
	}

	return time.Unix(m.AddedAt, 0)
}

// Artist returns the item's artist: an artist's name, an album's artist, or a track's own
// artist when it has one and its album artist otherwise.
//
// Returns:
//   - string: the artist.
func (m *Metadata) Artist() string {
	switch m.Type {
	case ItemArtist:
		return m.Title
	case ItemAlbum:
		return m.ParentTitle
	default:
		return cmp.Or(m.OriginalTitle, m.GrandparentTitle)
	}
}

// File returns a track's first file.
//
// Returns:
//   - Part: the file.
//   - bool: whether the track has a file.
func (m *Metadata) File() (Part, bool) {
	for _, media := range m.Media {
		if len(media.Part) > 0 {
			return media.Part[0], true
		}
	}

	return Part{}, false
}

// Length returns the item's length.
//
// Returns:
//   - [time.Duration]: the length.
func (m *Metadata) Length() time.Duration {
	return time.Duration(m.Duration) * time.Millisecond
}

// ReleaseYear returns the item's year, or its album's when it has none.
//
// Returns:
//   - int: the year, or 0.
func (m *Metadata) ReleaseYear() int {
	return cmp.Or(m.Year, m.ParentYear)
}

// items returns the listed items that have a rating key, with the fields the server hoisted
// onto the body filled back in.
//
// Returns:
//   - []Metadata: the items.
func (b *listingBody) items() []Metadata {
	items := withKeys(b.Metadata, b.Directory)

	for i := range items {
		item := &items[i]

		item.ParentTitle = cmp.Or(item.ParentTitle, b.ParentTitle)
		item.GrandparentTitle = cmp.Or(item.GrandparentTitle, b.GrandparentTitle)
		item.ParentYear = cmp.Or(item.ParentYear, b.ParentYear)
		item.ParentIndex = cmp.Or(item.ParentIndex, b.ParentIndex)
	}

	return items
}

// checkKey refuses a key that is not all digits. Keys can come back from the saved queue, so
// each one is checked before it becomes part of a path.
//
// Parameters:
//   - key: the library or item key.
//
// Returns:
//   - error: [ErrBadKey], or nil.
func checkKey(key string) error {
	notDigit := func(r rune) bool { return r < '0' || r > '9' }

	if key == "" || strings.ContainsFunc(key, notDigit) {
		return fmt.Errorf("%q: %w", key, ErrBadKey)
	}

	return nil
}

// withKeys returns the items of lists that have a rating key. An item without one cannot be
// opened, so it is left out.
//
// Parameters:
//   - lists: the lists of items.
//
// Returns:
//   - []Metadata: the items with a rating key, in a new slice.
func withKeys(lists ...[]Metadata) []Metadata {
	return slices.DeleteFunc(slices.Concat(lists...), func(item Metadata) bool { return item.RatingKey == "" })
}
