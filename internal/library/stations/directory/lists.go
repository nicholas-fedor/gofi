// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package directory

import (
	"context"
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"
)

// Count is a tag, country, or language with how many working stations have it.
type Count struct {
	// Name is the tag, the country's name, or the language, such as jazz, France, or french.
	Name string
	// Code is a country's ISO 3166-1 code in upper case, such as FR. For a language it is the ISO
	// 639 code in lower case, such as fr. It is "" for a tag and for a language without one.
	Code string
	// Stations counts the working stations.
	Stations int
}

// The lists radio-browser keeps, by path.
const (
	// tagsPath lists the tags.
	tagsPath = "/json/tags"
	// countriesPath lists the countries.
	countriesPath = "/json/countries"
	// languagesPath lists the languages.
	languagesPath = "/json/languages"
	// listLimit is the most entries fetched of a list, those with the most stations. The directory
	// knows thousands of tags, most of them on a station or two.
	listLimit = 1000
)

// Tags returns the tags with the most working stations, the most first and at most 1,000 of them.
// The list is fetched once, and kept for the client's life.
//
// Parameters:
//   - ctx: bounds the requests.
//
// Returns:
//   - []Count: the tags.
//   - error: the request failure, as [Client] describes it.
func (c *Client) Tags(ctx context.Context) ([]Count, error) {
	return c.list(ctx, tagsPath)
}

// Countries returns the countries with working stations, most stations first. The list is fetched
// once, and kept for the client's life.
//
// Parameters:
//   - ctx: bounds the requests.
//
// Returns:
//   - []Count: the countries, each with its code.
//   - error: the request failure, as [Client] describes it.
func (c *Client) Countries(ctx context.Context) ([]Count, error) {
	return c.list(ctx, countriesPath)
}

// Languages returns the languages working stations speak, most stations first. The list is fetched
// once, and kept for the client's life.
//
// Parameters:
//   - ctx: bounds the requests.
//
// Returns:
//   - []Count: the languages, each with its code when it has one.
//   - error: the request failure, as [Client] describes it.
func (c *Client) Languages(ctx context.Context) ([]Count, error) {
	return c.list(ctx, languagesPath)
}

// list returns a list, from memory when it was fetched before. An entry is listed only when it has
// a name and at least one working station.
//
// Parameters:
//   - ctx: bounds the requests.
//   - path: the list's path.
//
// Returns:
//   - []Count: a copy of the list.
//   - error: the request failure.
func (c *Client) list(ctx context.Context, path string) ([]Count, error) {
	kept, ok := c.kept(path)
	if ok {
		return kept, nil
	}

	query := url.Values{
		"order": {"stationcount"}, "reverse": {trueText}, "hidebroken": {trueText},
		"limit": {strconv.Itoa(listLimit)},
	}

	var wire []wireCount

	err := c.getJSON(ctx, path, query, &wire)
	if err != nil {
		return nil, fmt.Errorf("list %s: %w", strings.TrimPrefix(path, "/json/"), err)
	}

	found := make([]Count, 0, len(wire))

	for i := range wire {
		entry := wire[i].count()
		if entry.Name != "" && entry.Stations > 0 {
			found = append(found, entry)
		}
	}

	c.keep(path, found)

	return slices.Clone(found), nil
}

// kept returns a list fetched before.
//
// Parameters:
//   - path: the list's path.
//
// Returns:
//   - []Count: a copy of the list.
//   - bool: whether the list was fetched before.
func (c *Client) kept(path string) ([]Count, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()

	kept, ok := c.lists[path]

	return slices.Clone(kept), ok
}

// keep keeps a list for the client's life.
//
// Parameters:
//   - path: the list's path.
//   - found: the list, which the client owns from now on.
func (c *Client) keep(path string, found []Count) {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.lists[path] = found
}
