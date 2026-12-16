// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package pms

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/nicholas-fedor/gofi/internal/audio"
)

// Metadata is one item of a music library: an artist, an album, a track or a playlist. Each
// type fills in the fields that apply to it. An album's ParentTitle is its artist. A track's
// ParentTitle is its album. Its ParentRatingKey is the album's rating key, its GrandparentTitle
// is the album's artist, and its GrandparentRatingKey is the artist's rating key.
type Metadata struct {
	// RatingKey identifies the item.
	RatingKey flexString `json:"ratingKey"`
	// ParentRatingKey identifies an album's artist, or a track's album.
	ParentRatingKey flexString `json:"parentRatingKey"`
	// GrandparentRatingKey identifies a track's album artist.
	GrandparentRatingKey flexString `json:"grandparentRatingKey"`
	// PlaylistItemID identifies a playlist's entry, for removing or moving it, or is "".
	PlaylistItemID flexString `json:"playlistItemID"` //nolint:tagliatelle // The Plex wire format names it so.
	// Type is the item type: [ItemArtist], [ItemAlbum] or [ItemTrack].
	Type string `json:"type"`
	// Title is an artist's name, or an album's or track's title.
	Title string `json:"title"`
	// TitleSort is the title the server sorts the item under, or "" when it sends none.
	TitleSort string `json:"titleSort"`
	// ParentTitle is an album's artist, or a track's album.
	ParentTitle string `json:"parentTitle"`
	// GrandparentTitle is a track's album artist.
	GrandparentTitle string `json:"grandparentTitle"`
	// OriginalTitle is a track's artist when it differs from the album artist.
	OriginalTitle string `json:"originalTitle"`
	// Thumb is the server path of the item's poster, such as an album's cover. A playlist has
	// one only when the user gave it a poster.
	Thumb string `json:"thumb"`
	// Composite is the server path of the image a playlist's server builds from its entries'
	// covers.
	Composite string `json:"composite"`
	// Media lists a track's files.
	Media []Media `json:"Media"` //nolint:tagliatelle // The Plex wire format capitalizes it.
	// Genres lists the item's genres. Listings may have them for albums only.
	Genres []Tag `json:"Genre"` //nolint:tagliatelle // The Plex wire format capitalizes it.
	// Duration is the length in milliseconds.
	Duration int64 `json:"duration"`
	// AddedAt is when the server added the item, in epoch seconds.
	AddedAt int64 `json:"addedAt"`
	// LastViewedAt is when the user last played the item, in epoch seconds, or 0 when the server
	// does not say. The server does not say for an item never played.
	LastViewedAt int64 `json:"lastViewedAt"`
	// LeafCount is the number of tracks of an album or an artist, or of items of a playlist.
	//
	// The API's mediaContainerWithPlaylistMetadata schema documents a playlist's leafCount as
	// "The number of items in the playlist".
	LeafCount int `json:"leafCount"`
	// ViewCount is how many times the item was played, or 0 when the server does not say. The
	// server does not say for an item never played.
	ViewCount int `json:"viewCount"`
	// Index is a track's number.
	Index int `json:"index"`
	// ParentIndex is a track's disc number.
	ParentIndex int `json:"parentIndex"`
	// Year is the item's own release year, or 0.
	Year int `json:"year"`
	// ParentYear is a track's album's release year, or 0.
	ParentYear int `json:"parentYear"`
	// Smart reports a playlist the server fills from a media query, which it runs again each time
	// the playlist is read.
	Smart bool `json:"smart"`
}

// Tag is one tag of an item, such as a genre.
type Tag struct {
	// Tag is the tag's name, such as Trip Hop.
	Tag string `json:"tag"`
}

// listResponse is the wrapper around a response that lists items.
type listResponse struct {
	// MediaContainer holds the response.
	MediaContainer listingBody `json:"MediaContainer"` //nolint:tagliatelle // The Plex wire format capitalizes it.
}

// listingBody is the body of a response that lists items, which may be one page of them. Plex
// may hoist a field that every item shares onto the body instead of repeating it, such as the
// album of an album's tracks. It may also list artists and albums as directories.
type listingBody struct {
	// ParentRatingKey is every item's parent rating key, when hoisted.
	ParentRatingKey flexString `json:"parentRatingKey"`
	// GrandparentRatingKey is every item's grandparent rating key, when hoisted.
	GrandparentRatingKey flexString `json:"grandparentRatingKey"`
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

// Level is one value of the server's loudness analysis of a track, such as its gain in dB or its
// peak. The server sends it as a number or as a numeric string.
type Level struct {
	// Value is the value, or 0 when the server did not send one.
	Value float64
	// Known reports whether the server sent a value.
	Known bool
}

// Library item types.
const (
	// ItemArtist is the type of artists.
	ItemArtist = "artist"
	// ItemAlbum is the type of albums.
	ItemAlbum = "album"
	// ItemTrack is the type of tracks.
	ItemTrack = "track"
)

var (
	// errBadKey is returned for a library or item key that is not all digits, as Plex's keys are.
	errBadKey = errors.New("not a Plex key")
	// errBadPage is returned for a page that starts before the first item or has a size below 1.
	errBadPage = errors.New("not a valid page")
)

// Children returns an item's children: an artist's albums, or an album's tracks in order.
//
// Parameters:
//   - ctx: bounds the call.
//   - ratingKey: the artist's or album's rating key.
//
// Returns:
//   - []Metadata: the children.
//   - error: an error before any request for a key that is not all digits, [ErrNotFound] for an
//     item the server does not have, or the call failure.
func (s *MediaServer) Children(ctx context.Context, ratingKey string) ([]Metadata, error) {
	err := checkKey(ratingKey)
	if err != nil {
		return nil, err
	}

	var result listResponse

	target := s.base.JoinPath("library", "metadata", url.PathEscape(ratingKey), "children")

	err = GetJSON(ctx, s.http, s.id, http.MethodGet, target, s.token, &result)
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

// Artist returns the item's artist. That is an artist's name or an album's artist. For a
// track, it is the track's own artist when it has one, and its album artist otherwise.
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
	encoding, ok := m.FileMedia()
	if !ok {
		return Part{}, false
	}

	return encoding.Part[0], true
}

// FileMedia returns the encoding that includes a track's first file, which [Metadata.File]
// returns.
//
// Returns:
//   - Media: the encoding, with at least one file.
//   - bool: whether the track has a file.
func (m *Metadata) FileMedia() (Media, bool) {
	for _, encoding := range m.Media {
		if len(encoding.Part) > 0 {
			return encoding, true
		}
	}

	return Media{}, false
}

// Genre returns the item's first genre.
//
// Returns:
//   - string: the genre, or "" when the response names none.
func (m *Metadata) Genre() string {
	if len(m.Genres) == 0 {
		return ""
	}

	return m.Genres[0].Tag
}

// LastViewed returns when the user last played the item.
//
// Returns:
//   - [time.Time]: the time, or the zero time when the server did not say.
func (m *Metadata) LastViewed() time.Time {
	if m.LastViewedAt == 0 {
		return time.Time{}
	}

	return time.Unix(m.LastViewedAt, 0)
}

// Length returns the item's length.
//
// Returns:
//   - [time.Duration]: the length, or 0 when unknown, negative or too long for a duration.
func (m *Metadata) Length() time.Duration {
	length, ok := audio.FrameTime(m.Duration, int(time.Second/time.Millisecond))
	if !ok {
		return 0
	}

	return length
}

// ReleaseYear returns the item's year, or its album's when it has none.
//
// Returns:
//   - int: the year, or 0.
func (m *Metadata) ReleaseYear() int {
	return cmp.Or(m.Year, m.ParentYear)
}

// AudioStream returns the file's first audio stream.
//
// Returns:
//   - Stream: the stream, or the zero stream when the response lists none.
func (p *Part) AudioStream() Stream {
	for _, stream := range p.Stream {
		if stream.StreamType == streamAudio {
			return stream
		}
	}

	return Stream{}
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

		item.ParentRatingKey = cmp.Or(item.ParentRatingKey, b.ParentRatingKey)
		item.GrandparentRatingKey = cmp.Or(item.GrandparentRatingKey, b.GrandparentRatingKey)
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
//   - error: an error for a key that is not all digits, or nil.
func checkKey(key string) error {
	notDigit := func(r rune) bool { return r < '0' || r > '9' }

	if key == "" || strings.ContainsFunc(key, notDigit) {
		return fmt.Errorf("%q: %w", key, errBadKey)
	}

	return nil
}

// checkPage refuses a page that starts before the first item or has a size below 1. Some servers
// read a page of none as no limit, which is slow on a large listing.
//
// Parameters:
//   - start: how many items to skip.
//   - size: the most items to return.
//
// Returns:
//   - error: an error for a page that starts before the first item or has a size below 1, or nil.
func checkPage(start, size int) error {
	if start < 0 || size < 1 {
		return fmt.Errorf("%d items from %d: %w", size, start, errBadPage)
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

// Get returns the value, for the gain data of a track.
//
// Returns:
//   - *float64: the value, or nil when the server did not send one.
func (l *Level) Get() *float64 {
	if !l.Known {
		return nil
	}

	return new(l.Value)
}

// UnmarshalJSON accepts a number, a numeric string or null. A value that is not a number counts
// as not sent, so one odd value cannot fail a whole listing.
//
// Parameters:
//   - raw: the JSON value.
//
// Returns:
//   - error: always nil.
func (l *Level) UnmarshalJSON(raw []byte) error {
	text := string(raw)

	var quoted string

	if json.Unmarshal(raw, &quoted) == nil {
		text = quoted
	}

	value, err := strconv.ParseFloat(strings.TrimSpace(text), 64)

	*l = Level{Value: value, Known: err == nil}

	if !l.Known {
		l.Value = 0
	}

	return nil
}
