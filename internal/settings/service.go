// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package settings

import "context"

// Lister reads settings, as gofi config list, gofi config get and gofi doctor read them. It reads
// the running gofi's over its socket ([Remote]), those in the database while no gofi runs
// ([Settings]), or every default before gofi first opened the data directory ([Defaults]).
type Lister interface {
	// Get returns the value of key.
	Get(ctx context.Context, key string) (Value, error)
	// List returns every setting's value, in registry order.
	List(ctx context.Context) ([]Value, error)
}

// Service changes settings, as gofi config set, reset and import change them. It changes them
// through the running gofi, which applies each change at once ([Remote]). Or it changes them in the
// database while no gofi runs ([Settings]).
type Service interface {
	Lister
	// Set validates args for key and stores the result.
	Set(ctx context.Context, key string, args []string) (Value, error)
	// Reset restores key to its default, or every setting when key is "".
	Reset(ctx context.Context, key string) error
	// SetAll validates and stores several settings in one write, returning the keys set.
	SetAll(ctx context.Context, values map[string][]string) ([]string, error)
}

// The settings of a database are read and changed as the commands ask.
var _ Service = (*Settings)(nil)
