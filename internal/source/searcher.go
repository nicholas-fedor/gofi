// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package source

import (
	"context"

	"github.com/nicholas-fedor/gofi/internal/catalog"
)

// Searcher finds the artists, albums and tracks of one source that match a query. It stays
// apart from [Browser], so a source can be browsed before it can be searched.
type Searcher interface {
	// Search returns up to limit matches of each kind for query, in the source's own order of
	// relevance. Each match carries the source's key. It stops and returns an error once ctx is
	// done. Its refs and errors never carry credentials. A kind other than [catalog.KindAll]
	// narrows the search to that kind. A source whose service finds each kind apart asks it for
	// that kind alone. Any other source may answer with every kind, and its caller keeps the one.
	//
	// Parameters:
	//   - ctx: bounds the requests.
	//   - query: the words to match, as the user typed them.
	//   - kind: the kind of match asked for, or [catalog.KindAll] for every kind.
	//   - limit: the most artists, the most albums and the most tracks to return.
	//
	// Returns:
	//   - catalog.Results: the matches by kind.
	//   - error: the failure to search.
	Search(ctx context.Context, query string, kind catalog.Kind, limit int) (catalog.Results, error)
}
