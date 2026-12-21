// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package podcast

import (
	"bytes"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library/podcasts"
)

// TestRefreshReports covers a refresh of several podcasts, each of which is reported, and a failure
// among them, which makes the command fail after the report. A data directory without podcasts says
// so.
func TestRefreshReports(t *testing.T) {
	t.Parallel()

	data := t.TempDir()

	var out bytes.Buffer

	require.NoError(t, refreshPodcasts(t.Context(), &out, data, "", newOptions(t).opts))
	assert.Equal(t, "No podcasts yet. Add one with gofi podcast add.\n", out.String())

	var broken atomic.Bool

	require.NoError(t, addURL(t, &out, data, newFeed(t, "Alpha", &broken)))
	require.NoError(t, addURL(t, &out, data, newFeed(t, "Beta", &atomic.Bool{})))

	broken.Store(true)
	out.Reset()

	err := refreshPodcasts(t.Context(), &out, data, "", newOptions(t).opts)
	require.ErrorIs(t, err, errSomeFailed)
	assert.Contains(t, out.String(), "Alpha: could not refresh: the server refused the feed: HTTP 502\n")
	assert.Contains(t, out.String(), "Beta: up to date\n")

	require.ErrorIs(t, refreshPodcasts(t.Context(), failingWriter{}, data, "Beta", newOptions(t).opts), errFull)
}

// TestRefreshText covers how a refresh is described.
func TestRefreshText(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "up to date", refreshText(&podcasts.Refreshed{}))
	assert.Equal(t, "1 new episode", refreshText(&podcasts.Refreshed{New: 1, Changed: true}))
	assert.Equal(t, "3 new episodes", refreshText(&podcasts.Refreshed{New: 3, Changed: true}))
	assert.Equal(t, "could not refresh: disk full", refreshText(&podcasts.Refreshed{Err: errFull}))
}
