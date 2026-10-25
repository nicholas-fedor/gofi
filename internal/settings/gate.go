// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package settings

import "context"

// BoolGate is a boolean setting seen as a gate, open while the setting is true, such as the one
// that turns an integration on and off.
type BoolGate struct {
	// cfg holds the setting.
	cfg Watcher
	// key is the setting.
	key Key[bool]
}

// NewBoolGate returns the gate of a boolean setting.
//
// Parameters:
//   - cfg: the settings.
//   - key: the setting.
//
// Returns:
//   - BoolGate: the gate.
func NewBoolGate(cfg Watcher, key Key[bool]) BoolGate {
	return BoolGate{cfg: cfg, key: key}
}

// Changes follows the setting's changes.
//
// Parameters:
//   - ctx: the lifetime of the channel.
//
// Returns:
//   - <-chan struct{}: receives a value after each change of the setting, and is closed once ctx
//     ends.
func (g BoolGate) Changes(ctx context.Context) <-chan struct{} {
	return g.cfg.Changes(ctx, g.key.name)
}

// Enabled reads the setting.
//
// Parameters:
//   - ctx: bounds the read.
//
// Returns:
//   - bool: the setting's value.
//   - error: the read failure.
func (g BoolGate) Enabled(ctx context.Context) (bool, error) {
	return Get(ctx, g.cfg, g.key)
}
