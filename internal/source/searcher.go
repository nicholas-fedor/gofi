// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package source

import (
	"context"

	"github.com/nicholas-fedor/gofi/internal/media"
)

// Searcher finds the artists, albums and tracks of one source that match a query. It stays
// apart from [Browser], so a source can be browsed before it can be searched.
//
//nolint:iface // Searcher is a plug-in contract. Its implementers and consumers live in other packages.
type Searcher interface {
	// Search returns up to limit matches of each kind for query, in the source's own order of
	// relevance. Each match carries the source's key. It stops and returns an error once ctx is
	// done, and its refs and errors never carry credentials.
	//
	// Parameters:
	//   - ctx: bounds the requests.
	//   - query: the words to match, as the user typed them.
	//   - limit: the most artists, the most albums and the most tracks to return.
	//
	// Returns:
	//   - media.Results: the matches by kind.
	//   - error: the failure to search.
	Search(ctx context.Context, query string, limit int) (media.Results, error)
}
