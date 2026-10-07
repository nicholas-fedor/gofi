// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package plex

import (
	"context"
	"errors"
	"io"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// errDown stands in for a connector that cannot reach the server.
var errDown = errors.New("down")

// fakeConnector hands out a server with a stale token until refreshed.
type fakeConnector struct {
	// stale is the server before a refresh.
	stale *Server
	// fresh is the server after one.
	fresh *Server
	// current is what Current returns.
	current *Server
	// refreshes counts refreshes.
	refreshes int
	// fail makes every call fail.
	fail bool
}

// Current returns the server in use.
//
// Returns:
//   - *Server: the server.
//   - error: errDown when failing.
func (c *fakeConnector) Current(context.Context) (*Server, error) {
	if c.fail {
		return nil, errDown
	}

	if c.current == nil {
		c.current = c.stale
	}

	return c.current, nil
}

// Refresh switches to the fresh server.
//
// Returns:
//   - *Server: the fresh server.
//   - error: errDown when failing.
func (c *fakeConnector) Refresh(context.Context) (*Server, error) {
	c.refreshes++
	c.current = c.fresh

	return c.fresh, nil
}

// TestSourceRefreshes covers a stream whose token expired being retried once with a refreshed
// token, then streaming without refreshing again.
func TestSourceRefreshes(t *testing.T) {
	t.Parallel()

	fake := newFakePlex(t)
	conn := &fakeConnector{stale: newTestServer(t, fake, "old"), fresh: newTestServer(t, fake, testServerToken)}
	source := NewSource(conn)
	ref := "/library/parts/7/1700000000/file.flac"

	for range 2 {
		stream, err := source.Open(t.Context(), ref)
		require.NoError(t, err)

		body, err := io.ReadAll(stream.Body)
		require.NoError(t, err)
		require.NoError(t, stream.Body.Close())
		assert.Equal(t, "fLaC", string(body))
		assert.Equal(t, "track.flac", stream.Name)
	}

	assert.Equal(t, 1, conn.refreshes)

	_, err := source.Open(t.Context(), "/library/parts/1/1/missing.flac")
	require.ErrorIs(t, err, ErrNotFound)

	conn.fail = true
	_, err = source.Open(t.Context(), ref)
	require.ErrorIs(t, err, errDown)
}
