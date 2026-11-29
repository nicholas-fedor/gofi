// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package resumetest

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/playback/resume"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// TestSave covers a saved queue left in a database, which reads back as it was given. That holds
// for a queue in the order it was added, a shuffled one with a position, and one with no current
// entry.
func TestSave(t *testing.T) {
	t.Parallel()

	a := queue.Item{Source: "local", Ref: "/music/a.flac", Title: "a", Duration: time.Minute}
	b := queue.Item{Source: "subsonic:1", Ref: "s1", Title: "b"}
	c := queue.Item{Source: "radio", Ref: "https://radio.example/live", Title: "c"}

	for name, saved := range map[string]queue.Saved{
		"added": {Items: []queue.Item{a, b}, Order: []int{0, 1}, Current: 0, Position: 0, Volume: 1},
		"shuffled": {
			Items: []queue.Item{a, b, c}, Order: []int{2, 0, 1}, Current: 1, Position: 42 * time.Second,
			Volume: 0.5, Repeat: queue.RepeatAll, Shuffle: true,
		},
		"none current": {Items: []queue.Item{c}, Order: []int{0}, Current: -1, Position: 0, Volume: 1},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "gofi.db"), store.Options{Migrations: nil})
			require.NoError(t, err)

			t.Cleanup(func() { _ = db.Close() })

			Save(t, db, &saved)

			got, err := resume.LoadFrom(db)(t.Context())
			require.NoError(t, err)
			assert.Equal(t, saved, got)
		})
	}
}
