// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package view

// SearchBox is what the Search view hands the header's search box to show.
type SearchBox struct {
	// ScopeTag is the tag the open box marks its scope with, whose clicks the Search view takes.
	ScopeTag any
	// Query is the search text, while the Search view shows.
	Query string
	// Scope names the sources the search asks, such as "all sources" or "Navidrome".
	Scope string
	// Kind names the kind of match a find asks for, such as albums, or is "" for a search of
	// every kind.
	Kind string
	// Open reports whether the Search view shows, which turns the box into its input.
	Open bool
	// Typing reports whether the input has focus, which lights the caret.
	Typing bool
}
