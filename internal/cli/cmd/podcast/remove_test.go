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

// TestRemove covers unsubscribing from a podcast, reported by its title, and a name that matches
// no podcast.
func TestRemove(t *testing.T) {
	t.Parallel()

	data := t.TempDir()

	var out bytes.Buffer

	require.NoError(t, addURL(t, &out, data, newFeed(t, "Alpha", &atomic.Bool{})))

	out.Reset()
	require.NoError(t, removePodcast(t.Context(), &out, data, "alpha", newOptions(t).opts))
	assert.Equal(t, "Removed Alpha.\n", out.String())

	require.ErrorIs(t, removePodcast(t.Context(), &out, data, "Alpha", newOptions(t).opts), podcasts.ErrNoPodcast)
}
