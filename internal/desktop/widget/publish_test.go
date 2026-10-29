// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package widget

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestPublisherDue covers which snapshots go out:
//   - the first one.
//   - not a position that moves as the widget moves it.
//   - a seek.
//   - a paused position that stays, and a paused position that moves.
//   - any change besides the position.
func TestPublisherDue(t *testing.T) {
	t.Parallel()

	var sent publisher

	playing := snapshot{
		Track: &track{Title: "Angel", Artist: "", Album: "", Source: "", ArtURL: "", Year: 0}, Status: "playing",
		Repeat: "off", UpNext: []entry{}, Version: 1, PositionMs: 10_000, DurationMs: 60_000, AtMs: 1_000_000,
		Volume: 1, Advancing: true, Loading: false, Shuffle: false, CanOpen: false, CanQuit: false,
	}

	steps := []struct {
		change func(snap *snapshot)
		name   string
		due    bool
	}{
		{name: "the first snapshot", change: func(*snapshot) {}, due: true},
		{name: "a tick", change: func(s *snapshot) { s.PositionMs, s.AtMs = 11_000, 1_001_000 }, due: false},
		{name: "a late tick", change: func(s *snapshot) { s.PositionMs, s.AtMs = 12_200, 1_002_000 }, due: false},
		{name: "a seek", change: func(s *snapshot) { s.PositionMs, s.AtMs = 40_000, 1_003_000 }, due: true},
		{name: "a pause", change: func(s *snapshot) { s.Status, s.Advancing = "paused", false }, due: true},
		{name: "a paused tick", change: func(s *snapshot) { s.AtMs = 1_010_000 }, due: false},
		{name: "a paused seek", change: func(s *snapshot) { s.PositionMs = 20_000 }, due: true},
		{name: "a volume change", change: func(s *snapshot) { s.Volume = 0.5 }, due: true},
	}

	next := playing

	for _, step := range steps {
		step.change(&next)

		due, err := sent.due(&next)
		require.NoError(t, err)
		assert.Equal(t, step.due, due, step.name)
	}
}
