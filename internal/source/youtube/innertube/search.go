// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package innertube

import (
	"context"
	"errors"

	"github.com/nicholas-fedor/gofi/internal/source/youtube/links"
)

const (
	// onlyVideos is the search page's encoded filter for videos.
	onlyVideos = "EgIQAfABAQ=="
	// noResults is how many results YouTube says a search without matches has.
	noResults = "0"
)

// SearchPlaylists finds the playlists that match a query. A page has 20.
//
// Parameters:
//   - ctx: bounds the requests, one for each page.
//   - query: the words to match.
//   - limit: the most playlists.
//
// Returns:
//   - []Playlist: the playlists, in YouTube's order, or none when YouTube says that nothing matches.
//   - error: a request's failure, or an error when gofi cannot read the answer.
func (c *Client) SearchPlaylists(ctx context.Context, query string, limit int) ([]Playlist, error) {
	return search(ctx, c, links.PlaylistFilter, query, limit, func(entry *item) (Playlist, bool) {
		return entry.LockupViewModel.playlist()
	})
}

// SearchVideos finds the videos that match a query. A page has 20.
//
// Parameters:
//   - ctx: bounds the requests, one for each page.
//   - query: the words to match.
//   - limit: the most videos.
//
// Returns:
//   - []Video: the videos, in YouTube's order, or none when YouTube says that nothing matches.
//   - error: a request's failure, or an error when gofi cannot read the answer.
func (c *Client) SearchVideos(ctx context.Context, query string, limit int) ([]Video, error) {
	return search(ctx, c, onlyVideos, query, limit, (*item).video)
}

// entries returns the entries of the page's sections.
//
// Returns:
//   - []item: the entries.
//   - string: the token of the next page, or "" for the last one.
func (a *searchAnswer) entries() ([]item, string) {
	sections := a.Contents.TwoColumnSearchResultsRenderer.PrimaryContents.SectionListRenderer.Contents

	for i := range a.OnResponseReceivedCommands {
		sections = append(sections, a.OnResponseReceivedCommands[i].AppendContinuationItemsAction.ContinuationItems...)
	}

	var (
		found []item
		next  string
	)

	for i := range sections {
		found = append(found, sections[i].ItemSectionRenderer.Contents...)

		if token := sections[i].token(); token != "" {
			next = token
		}
	}

	return found, next
}

// search reads the pages of a search.
//
// Parameters:
//   - ctx: bounds the requests.
//   - client: the client.
//   - filter: the encoded filter.
//   - query: the words to match.
//   - limit: the most results.
//   - read: returns the result an entry shows, and whether it shows one.
//
// Returns:
//   - []T: the results, in YouTube's order, or none when YouTube says that nothing matches.
//   - error: a request's failure, or an error when no entry shows a result otherwise.
func search[T any](
	ctx context.Context, client *Client, filter, query string, limit int, read func(entry *item) (T, bool),
) ([]T, error) {
	var first request

	first.Query, first.Params = query, filter

	none := false

	found, err := gather(&first, limit, func(ask *request) ([]T, *request, error) {
		var answer searchAnswer

		err := client.post(ctx, &site, endpointSearch, ask, &answer)
		if err != nil {
			return nil, nil, err
		}

		none = answer.EstimatedResults == noResults

		entries, next := answer.entries()

		return readAll(entries, read), nextPage(next), nil
	})
	if none && errors.Is(err, errUnreadable) {
		return nil, nil
	}

	return found, err
}
