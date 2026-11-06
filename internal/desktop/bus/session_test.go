// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build linux

package bus

import (
	"context"
	"errors"
	"testing"

	"github.com/godbus/dbus/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/desktop/bus/bustest"
)

// errNoDial stands in for a dial that fails.
var errNoDial = errors.New("no bus here")

// newTestSession returns a session over a private bus daemon, which counts its dials.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *Session: the session, closed when the test ends.
//   - *int: how many times it dialed.
func newTestSession(t *testing.T) (*Session, *int) {
	t.Helper()

	address := bustest.Start(t)
	dials := 0

	s := NewSession(func(ctx context.Context) (*dbus.Conn, error) {
		dials++

		return Dial(ctx, address)
	})
	t.Cleanup(func() { _ = s.Close() })

	return s, &dials
}

// TestSessionShares covers one connection shared by every caller, a new one dialed once it
// closed, no connection after Close, and a failed dial handed back.
func TestSessionShares(t *testing.T) {
	t.Parallel()

	s, dials := newTestSession(t)

	first, err := s.Conn(t.Context())
	require.NoError(t, err)

	again, err := s.Conn(t.Context())
	require.NoError(t, err)
	assert.Same(t, first, again)
	assert.Equal(t, 1, *dials)

	require.NoError(t, first.Close())

	redialed, err := s.Conn(t.Context())
	require.NoError(t, err)
	assert.NotSame(t, first, redialed, "a closed connection is dialed again")
	assert.Equal(t, 2, *dials)

	require.NoError(t, s.Close())
	require.NoError(t, s.Close(), "a second close is no error")
	assert.False(t, redialed.Connected())

	_, err = s.Conn(t.Context())
	require.ErrorIs(t, err, ErrUnreachable)
	assert.Equal(t, 2, *dials, "no dial after Close")

	failing := NewSession(func(context.Context) (*dbus.Conn, error) { return nil, errNoDial })

	_, err = failing.Conn(t.Context())
	require.ErrorIs(t, err, errNoDial)
	assert.NoError(t, failing.Close(), "a session that never dialed closes")
}
