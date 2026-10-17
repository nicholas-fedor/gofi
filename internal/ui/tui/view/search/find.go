// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package search

import (
	"github.com/nicholas-fedor/gofi/internal/sources/search"
)

// Find starts a find: an empty search scoped to one source that asks it for one kind of match.
// The scope of the search before the find is kept, and comes back as the find ends. A find
// started while another holds its results keeps the scope from before the first.
//
// Parameters:
//   - scope: the Key of the source to search.
//   - kind: the kind of match to ask for.
func (s *State) Find(scope string, kind search.Kind) {
	if s.kind == search.KindAll {
		s.before = s.scope
	}

	s.scope, s.kind, s.query = scope, kind, ""
	s.restart()
}

// endFind ends a find: the search asks for every kind again, in the scope it had before the
// find. A search that is no find stays as it is.
func (s *State) endFind() {
	if s.kind == search.KindAll {
		return
	}

	s.scope, s.kind, s.before = s.before, search.KindAll, ""
}
