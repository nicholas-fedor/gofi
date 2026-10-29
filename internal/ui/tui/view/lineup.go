// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package view

import "context"

// Lineup is the TUI's sources as a view lists from them: the generation of the requests made
// for the active source, and the outcome of each call. A source switch or a refresh starts a new
// generation, and an answer from an old one is stale. Only the update loop calls it.
type Lineup interface {
	// Generation returns the current generation's context and number. The context ends when
	// the next generation starts. Answers carry the number so stale ones can be dropped.
	Generation() (context.Context, uint64)
	// Report sets the status of the source with key from the outcome of a call made for it in
	// generation gen. The outcome of a call from an old generation or of a canceled call says
	// nothing about the source and is dropped.
	Report(gen uint64, key string, err error)
}

// CountingLineup is the lineup as a view that counts what it lists uses it, such as the Albums
// view, whose counts the sidebar shows.
//
//nolint:iface // Declared once here for the views below, which take or embed it.
type CountingLineup interface {
	Lineup

	// Tallied records how many of what the view lists the source with key holds, once a
	// listing has told.
	Tallied(key string, total int)
}
