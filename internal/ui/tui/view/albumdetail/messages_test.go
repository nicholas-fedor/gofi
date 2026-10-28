// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package albumdetail

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view/albumdetail/mocks"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/detail"
)

// TestUpdateLandsTheOpenAlbum covers only the answer for the open album in the latest generation
// landing, and its outcome setting the source's status.
func TestUpdateLandsTheOpenAlbum(t *testing.T) {
	t.Parallel()

	s, lineup := newDetail(t, mocks.NewMockControls(t))
	lineup.gen = 2

	s.Load(&tracksBrowser{err: nil, tracks: nil, asked: nil})

	// tests lists answers that land or are dropped.
	tests := []struct {
		name string
		msg  tracksMsg
		want bool
	}{
		{"older generation", tracksMsg{err: nil, key: source.LocalKey, ref: "mezzanine", tracks: nil, gen: 1}, false},
		{"other album", tracksMsg{err: nil, key: source.LocalKey, ref: "dummy", tracks: nil, gen: 2}, false},
		{"other source", tracksMsg{err: nil, key: "subsonic:3", ref: "mezzanine", tracks: nil, gen: 2}, false},
		{"open album", tracksMsg{
			err: nil, key: source.LocalKey, ref: "mezzanine", tracks: designtest.DetailTracks(), gen: 2,
		}, true},
	}

	for _, tt := range tests {
		cmd, ok := s.Update(tt.msg)

		assert.True(t, ok, tt.name)
		assert.Nil(t, cmd, tt.name)
		assert.Equal(t, tt.want, len(lineup.reports) == 1, tt.name)
	}

	assert.True(t, s.list.Loaded)
	assert.Len(t, s.list.Tracks, 11)
	assert.Equal(t, []report{{err: nil, key: source.LocalKey, gen: 2}}, lineup.reports)
}

// TestUpdateLandsFailure covers a failed load keeping the detail out of its loaded state with the
// error, reporting it, and a new load clearing both for the next answer.
func TestUpdateLandsFailure(t *testing.T) {
	t.Parallel()

	s, lineup := newDetail(t, mocks.NewMockControls(t))
	fail := &tracksBrowser{err: errDetailGone, tracks: nil, asked: nil}

	_, ok := s.Update(s.Load(fail)())
	require.True(t, ok)

	require.ErrorIs(t, s.list.Err, errDetailGone)
	assert.False(t, s.list.Loaded)
	require.Len(t, lineup.reports, 1)
	require.ErrorIs(t, lineup.reports[0].err, errDetailGone)

	lineup.gen = 2
	s.Load(fail)

	require.NoError(t, s.list.Err)
	assert.False(t, s.list.Loaded)
	assert.Equal(t, uint64(2), s.list.Gen)
}

// TestUpdateOthers covers the messages the detail leaves, and the tracks of a detail that has
// closed, which it takes and drops.
func TestUpdateOthers(t *testing.T) {
	t.Parallel()

	s, _ := newDetail(t, mocks.NewMockControls(t))

	_, ok := s.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	assert.False(t, ok, "a key is no message of the detail's")

	var closed *State

	cmd, ok := closed.Update(tracksMsg{err: nil, key: source.LocalKey, ref: "mezzanine", tracks: nil, gen: 1})
	assert.True(t, ok, "the tracks of a closed detail are still the detail's")
	assert.Nil(t, cmd)

	_, ok = closed.Update(detail.BackMsg{})
	assert.False(t, ok)
}
