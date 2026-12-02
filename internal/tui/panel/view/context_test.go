// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package view

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/tui/components/menu"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
)

// TestEntries covers the entries a track's menu takes from a list: Play and Add to queue, with Add
// album after them where A adds the album.
func TestEntries(t *testing.T) {
	t.Parallel()

	assert.Equal(t, []string{"Play", "Add to queue"}, labelsOf(PlayEntries()))
	assert.Equal(t, []string{"Play", "Add to queue", "Add album"}, labelsOf(TrackEntries()))
	assert.Equal(t, []string{keymap.Enter, keymap.Add, keymap.AddAlbum}, []string{
		TrackEntries()[0].Key, TrackEntries()[1].Key, TrackEntries()[2].Key,
	})
}

// labelsOf returns the labels of a menu's entries.
//
// Parameters:
//   - items: the entries.
//
// Returns:
//   - []string: the labels.
func labelsOf(items []menu.ContextItem) []string {
	labels := make([]string, 0, len(items))
	for _, item := range items {
		labels = append(labels, item.Label)
	}

	return labels
}
