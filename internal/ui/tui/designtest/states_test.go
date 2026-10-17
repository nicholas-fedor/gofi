// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package designtest

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/sources"
)

// TestState covers the design state: thirteen local tracks with the first playing.
func TestState(t *testing.T) {
	t.Parallel()

	st := State()

	require.Len(t, st.Queue, 13)
	assert.Equal(t, 0, st.Index())
	assert.Equal(t, "Dissolved Girl", st.Queue[0].Item.Title)
	assert.Equal(t, sources.LocalKey, st.Queue[0].Item.Source)
	assert.Equal(t, MinSec(6, 5), st.Duration)
}

// TestHistoryState covers the history state: five tracks played before Dissolved Girl, with IDs
// counted again from one.
func TestHistoryState(t *testing.T) {
	t.Parallel()

	st := HistoryState()

	require.Len(t, st.Queue, 18)
	assert.Equal(t, 5, st.Index())
	assert.Equal(t, "Angel", st.Queue[0].Item.Title)
	assert.Equal(t, "Dissolved Girl", st.Queue[5].Item.Title)

	for i, entry := range st.Queue {
		assert.Equal(t, uint64(i+1), entry.ID)
	}
}

// TestServerState covers the server state: the history state with every track from the
// Navidrome server.
func TestServerState(t *testing.T) {
	t.Parallel()

	st := ServerState()

	require.Len(t, st.Queue, 18)

	for _, entry := range st.Queue {
		assert.Equal(t, ServerKey, entry.Item.Source)
	}
}
