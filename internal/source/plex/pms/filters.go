// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package pms

import (
	"context"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/nicholas-fedor/gofi/internal/catalog"
)

// filterResponse is the wrapper around a response that lists the choices of a library's filter.
type filterResponse struct {
	// MediaContainer holds the response.
	MediaContainer filterBody `json:"MediaContainer"` //nolint:tagliatelle // The Plex wire format capitalizes it.
}

// filterBody is the body of a response that lists the choices of a library's filter.
type filterBody struct {
	// Directory lists the choices.
	Directory []filterChoice `json:"Directory"` //nolint:tagliatelle // The Plex wire format capitalizes it.
}

// filterChoice is one choice of a library's filter, such as one genre or one decade.
type filterChoice struct {
	// Key is the choice's value, such as a genre's tag ID or a decade's first year. A media
	// provider may send it as a path whose query holds the value instead.
	Key string `json:"key"`
	// Title names the choice, such as Trip Hop or 1990s.
	Title string `json:"title"`
}

// The filters of a music library's albums. Each is a field of a media query, and the library
// lists its choices at the path named for it.
const (
	// genreFilter is the albums' genre, a tag field whose values are tag IDs.
	genreFilter = "genre"
	// decadeFilter is the albums' decade, an integer field whose values are first years.
	decadeFilter = "decade"
)

// AlbumDecades returns the decades a music library's albums come from, through the library's
// decade filter.
//
// Parameters:
//   - ctx: bounds the call.
//   - sectionKey: the library's key.
//
// Returns:
//   - []int: each decade's first year, such as 1990, in the server's order. A choice whose value is
//     not a year is left out.
//   - error: an error before any request for a key that is not all digits, or the call failure.
func (s *MediaServer) AlbumDecades(ctx context.Context, sectionKey string) ([]int, error) {
	choices, err := s.filterChoices(ctx, sectionKey, decadeFilter)
	if err != nil {
		return nil, err
	}

	decades := make([]int, 0, len(choices))

	for i := range choices {
		year, convErr := strconv.Atoi(choices[i].value(decadeFilter))
		if convErr == nil && year > 0 {
			decades = append(decades, catalog.DecadeOf(year))
		}
	}

	return decades, nil
}

// AlbumGenres returns the genres of a music library's albums, through the library's genre
// filter. The library keys each genre with a tag ID of its own, which [MediaServer.Albums] looks up
// by the genre's name.
//
// Parameters:
//   - ctx: bounds the call.
//   - sectionKey: the library's key.
//
// Returns:
//   - []string: the genres' names, in the server's order. A choice that lacks a name or a value
//     is left out.
//   - error: an error before any request for a key that is not all digits, or the call failure.
func (s *MediaServer) AlbumGenres(ctx context.Context, sectionKey string) ([]string, error) {
	choices, err := s.filterChoices(ctx, sectionKey, genreFilter)
	if err != nil {
		return nil, err
	}

	names := make([]string, 0, len(choices))

	for i := range choices {
		if choices[i].Title != "" && choices[i].value(genreFilter) != "" {
			names = append(names, choices[i].Title)
		}
	}

	return names, nil
}

// genreValue returns the value that selects a genre's albums in a music library: the tag ID the
// library keys the genre with.
//
// Parameters:
//   - ctx: bounds the call.
//   - sectionKey: the library's key.
//   - name: the genre's name, as [MediaServer.AlbumGenres] lists it.
//
// Returns:
//   - string: the tag ID, or "" when none of the library's albums has the genre.
//   - error: an error before any request for a key that is not all digits, or the call failure.
func (s *MediaServer) genreValue(ctx context.Context, sectionKey, name string) (string, error) {
	choices, err := s.filterChoices(ctx, sectionKey, genreFilter)
	if err != nil {
		return "", err
	}

	for i := range choices {
		if choices[i].Title == name {
			return choices[i].value(genreFilter), nil
		}
	}

	return "", nil
}

// filterChoices returns the choices of one filter of a music library's albums, such as its
// genres. The library lists them at the path named for the filter. The album type in the query
// limits them to the choices of the library's albums, which excludes those of its artists.
//
// Parameters:
//   - ctx: bounds the call.
//   - sectionKey: the library's key.
//   - filter: the filter's field, genre or decade.
//
// Returns:
//   - []filterChoice: the choices, in the server's order.
//   - error: an error before any request for a key that is not all digits, or the call failure.
func (s *MediaServer) filterChoices(ctx context.Context, sectionKey, filter string) ([]filterChoice, error) {
	err := checkKey(sectionKey)
	if err != nil {
		return nil, err
	}

	target := s.base.JoinPath("library", "sections", url.PathEscape(sectionKey), url.PathEscape(filter))

	target.RawQuery = url.Values{typeParam: {albumType}}.Encode()

	var result filterResponse

	err = GetJSON(ctx, s.http, s.id, http.MethodGet, target, s.token, &result)
	if err != nil {
		return nil, err
	}

	return result.MediaContainer.Directory, nil
}

// value returns the value that selects the choice's items through the filter's field. A library
// sends the value itself as the key. A media provider may send a path instead, whose query names
// the field, such as /library/sections/3/all?genre=176.
//
// Parameters:
//   - field: the filter's field, such as genre.
//
// Returns:
//   - string: the value, or "" when the key holds none.
func (c *filterChoice) value(field string) string {
	if !strings.ContainsAny(c.Key, "/?") {
		return c.Key
	}

	target, err := url.Parse(c.Key)
	if err != nil {
		return ""
	}

	return target.Query().Get(field)
}
