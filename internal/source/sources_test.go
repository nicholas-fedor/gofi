// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package source

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/media"
)

// silent is a source that opens nothing.
type silent struct {
	// name tells one silent source from another.
	name string
}

// errNoStream is the failure of a source that opens nothing.
var errNoStream = errors.New("no stream")

// Open opens nothing.
//
// Returns:
//   - *media.Stream: nil.
//   - error: always errNoStream.
func (silent) Open(context.Context, string) (*media.Stream, error) {
	return nil, errNoStream
}

// TestRegistry covers looking a player up by its source's key, a later player under the same
// key replacing the first, and a key nothing is registered under.
func TestRegistry(t *testing.T) {
	t.Parallel()

	registry := NewRegistry()
	registry.Register("local", Player{Open: silent{name: "first"}})

	player, err := registry.Lookup("local")
	require.NoError(t, err)
	assert.Equal(t, silent{name: "first"}, player.Open)
	assert.Nil(t, player.Seek, "the player cannot seek")

	registry.Register("local", Player{Open: silent{name: "second"}})

	player, err = registry.Lookup("local")
	require.NoError(t, err)
	assert.Equal(t, silent{name: "second"}, player.Open)

	_, err = registry.Lookup("nowhere")
	require.ErrorIs(t, err, ErrUnknownSource)
}
