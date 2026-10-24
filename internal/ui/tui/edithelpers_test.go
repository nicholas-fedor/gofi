// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"

	"github.com/nicholas-fedor/gofi/internal/sources/roster"
	youtubedialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/youtube"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/require"
)

// landOpen runs what a YouTube dialog starts as it opens, the check of yt-dlp and the search for
// the browsers, and hands the dialog their outcomes, which it must take.
//
// Parameters:
//   - t: the test.
//   - d: the dialog.
func landOpen(t *testing.T, d *youtubedialog.Dialog[roster.Source]) {
	t.Helper()

	cmd := d.Open()
	require.NotNil(t, cmd)

	msgs := []tea.Msg{cmd()}
	if batch, ok := msgs[0].(tea.BatchMsg); ok {
		msgs = msgs[:0]

		for _, each := range batch {
			msgs = append(msgs, each())
		}
	}

	for _, msg := range msgs {
		_, _, ok := d.Land(msg)
		require.True(t, ok)
	}
}
