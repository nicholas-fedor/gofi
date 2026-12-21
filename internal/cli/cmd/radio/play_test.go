// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package radio

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/ipc"
)

// fakePlayer plays stations by returning err, and keeps the name it was asked for.
type fakePlayer struct {
	// err is what PlayStation returns.
	err error
	// played is the name of the last station asked for.
	played string
}

// PlayStation keeps name and returns the player's error.
//
// Parameters:
//   - name: the station name.
//
// Returns:
//   - error: the player's error.
func (p *fakePlayer) PlayStation(_ context.Context, name string) error {
	p.played = name

	return p.err
}

// TestPlayStation covers a station played by its name. A failure of the running gofi passes through
// as it is, and another failure names what failed.
func TestPlayStation(t *testing.T) {
	t.Parallel()

	ctx := t.Context()

	player := &fakePlayer{err: nil, played: ""}
	require.NoError(t, playStation(ctx, player, "Groove Salad"))
	assert.Equal(t, "Groove Salad", player.played)

	server := &ipc.Error{Message: "station not found", Code: ipc.CodeInvalidParams}
	assert.Equal(t, server, playStation(ctx, &fakePlayer{err: server, played: ""}, "Nope"), "not wrapped again")

	broken := errors.New("connection reset")
	require.EqualError(t, playStation(ctx, &fakePlayer{err: broken, played: ""}, "Nope"),
		"play station: connection reset")
}
