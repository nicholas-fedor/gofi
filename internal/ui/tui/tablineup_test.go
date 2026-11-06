// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/source"
)

// errTabLoad is the failure of a tab's call in the tests.
var errTabLoad = errors.New("server unreachable")

// TestTabLineupReport covers a tab's reports. Each sets its source's status, and a failure of the
// current generation is logged under the tab's title. A canceled call, a source that offers no
// such listing, and a call of an older generation log nothing.
func TestTabLineupReport(t *testing.T) {
	t.Parallel()

	// tests lists the outcome reported, whether it is from an older generation, and whether it is
	// logged.
	tests := []struct {
		err    error
		name   string
		stale  bool
		logged bool
	}{
		{name: "fine", err: nil},
		{name: "failed", err: errTabLoad, logged: true},
		{name: "canceled", err: fmt.Errorf("load: %w", context.Canceled)},
		{name: "no such listing", err: fmt.Errorf("load: %w", errors.ErrUnsupported)},
		{name: "older generation", err: errTabLoad, stale: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var logs bytes.Buffer

			log := zerolog.New(&logs)
			set := newLineup(t.Context(), []source.Connection{trackSource(source.LocalKey, localName, nil)})
			tabs := tabLineup{lineup: set, kind: kindTracks, log: &log, title: "Tracks"}
			_, gen := tabs.Generation()

			if tt.stale {
				set.bump()
			}

			tabs.Report(gen, source.LocalKey, tt.err)

			assert.Equal(t, tt.logged, logs.Len() > 0)

			if tt.logged {
				assert.Contains(t, logs.String(), `"tab":"Tracks"`)
				assert.Equal(t, source.StatusOffline, set.all()[0].Status)
			}
		})
	}
}

// TestTabLineupSources covers the active source and the source menu's choices a tab reads. The
// choices leave out the sources that keep playlists alone, and count each source's albums once
// gofi knows them.
func TestTabLineupSources(t *testing.T) {
	t.Parallel()

	lists := trackSource("lists:1", "lists", nil)
	lists.PlaylistsOnly = true

	set := newLineup(t.Context(), []source.Connection{trackSource(source.LocalKey, localName, nil), lists})
	tabs := tabLineup{lineup: set, kind: kindTracks, log: nil, title: "Tracks"}

	active, ok := tabs.Active()
	require.True(t, ok)
	assert.Equal(t, source.LocalKey, active.Key)

	set.tallied(source.LocalKey, kindAlbums, 12)

	choices := tabs.Choices()
	require.Len(t, choices, 1)
	assert.Equal(t, localName, choices[0].Name)
	assert.Equal(t, 12, choices[0].Count)
	assert.True(t, choices[0].Counted)

	_, ok = tabLineup{lineup: newLineup(t.Context(), nil), kind: kindTracks}.Active()
	assert.False(t, ok, "no source")
}
