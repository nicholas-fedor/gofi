// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package innertube

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestLockup covers what a lockup shows. A playlist is no video, a video is no playlist, and one
// without rows has no owner.
func TestLockup(t *testing.T) {
	t.Parallel()

	var listed searchAnswer

	require.NoError(t, json.Unmarshal(fixture(t, "playlists.json"), &listed))

	entries, _ := listed.entries()
	require.Len(t, entries, 3)

	playlist, video := &entries[0].LockupViewModel, &entries[2].LockupViewModel

	_, ok := playlist.playlist()
	assert.True(t, ok)

	_, ok = playlist.video()
	assert.False(t, ok)

	_, ok = video.playlist()
	assert.False(t, ok)

	found, ok := video.video()
	assert.True(t, ok)
	assert.Equal(t, "The Coastals", found.Channel)

	video.Metadata.LockupMetadataViewModel.Metadata.ContentMetadataViewModel.MetadataRows = nil

	assert.Empty(t, video.owner())
}
