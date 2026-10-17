// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestYouTubeName covers the display name of a YouTube source: YouTube for a source named after
// its kind in any case, and any other name as the user chose it.
func TestYouTubeName(t *testing.T) {
	t.Parallel()

	for name, want := range map[string]string{
		"youtube": "YouTube", "YOUTUBE": "YouTube", "YouTube": "YouTube", "yt": "yt", "youtube-2": "youtube-2",
	} {
		assert.Equal(t, want, youtubeName(name), name)
	}
}
