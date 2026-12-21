// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package sourcecard

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/sourcelist"
	"github.com/nicholas-fedor/gofi/internal/tui/components/menu"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// TestListed covers the mark, label, and label color of each status, beside a source's name: the
// count once known, or the status word of a server that needs attention in place of the count.
func TestListed(t *testing.T) {
	t.Parallel()

	// tests lists each source's status and count with how it should show.
	tests := []struct {
		// name names the case.
		name string
		// mark is the status mark.
		mark string
		// label is the text after the name.
		label string
		// tone is the color of the mark.
		tone theme.Token
		// labelTone is the color of the label.
		labelTone theme.Token
		// status is the source's status.
		status source.Status
		// count is how many the source lists.
		count int
		// counted reports whether count is known.
		counted bool
	}{
		{
			name: "connected with a count", status: source.StatusConnected, count: 1046, counted: true,
			mark: "●", tone: theme.Success, label: "1,046", labelTone: theme.TextDim,
		},
		{
			name: "connected without a count", status: source.StatusConnected,
			mark: "●", tone: theme.Success, label: "", labelTone: theme.TextDim,
		},
		{
			name: "not checked yet", status: source.StatusUnchecked,
			mark: "●", tone: theme.TextDim, label: "", labelTone: theme.TextDim,
		},
		{
			name: "sign in hides the count", status: source.StatusSignIn, count: 9, counted: true,
			mark: "▲", tone: theme.Warning, label: "sign in", labelTone: theme.Warning,
		},
		{
			name: "offline hides the count", status: source.StatusOffline, count: 9, counted: true,
			mark: "×", tone: theme.Error, label: "offline", labelTone: theme.Error,
		},
		{
			name: "unknown status", status: source.Status(0),
			mark: "●", tone: theme.TextDim, label: "", labelTone: theme.TextDim,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			badge := Listed(tt.status)
			label, labelTone := Label(&badge, tt.count, tt.counted)

			assert.Equal(t, tt.mark, badge.Mark)
			assert.Equal(t, tt.tone, badge.Tone)
			assert.Equal(t, tt.label, label)
			assert.Equal(t, tt.labelTone, labelTone)
		})
	}
}

// TestMenuEntry covers a source as a source menu lists it: its key and name, and its mark and
// label, each with its color.
func TestMenuEntry(t *testing.T) {
	t.Parallel()

	entry := MenuEntry(&sourcelist.Choice{
		Key: "subsonic:3", Name: "attic", Host: "", Count: 9, Status: source.StatusSignIn, Counted: true,
	})

	assert.Equal(t, menu.SourceEntry{
		Key: "subsonic:3", Name: "attic", Mark: "▲", MarkTone: theme.Warning, Label: "sign in", LabelTone: theme.Warning,
	}, entry)
}
