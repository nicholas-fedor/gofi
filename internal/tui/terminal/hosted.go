// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package terminal

import (
	"context"

	tea "charm.land/bubbletea/v2"
)

// Hosted is a model a program runs, with what only the model knows about running it.
type Hosted interface {
	tea.Model

	// Follow hands send what the model follows from outside it, as its messages, until ctx ends.
	Follow(ctx context.Context, send func(tea.Msg))
	// Filter is the program's filter of every message, such as one that acts as the program
	// quits.
	Filter(msg tea.Msg) tea.Msg
	// Detach returns the message that quits the program gracefully, as its context ends.
	Detach() tea.Msg
	// Farewell returns what the program writes to its terminal on the way out, such as the
	// deletes of the pictures it uploaded.
	Farewell() string
	// Reattach readies a model kept between terminals for the next one.
	Reattach()
}
