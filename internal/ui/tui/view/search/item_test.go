// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package search

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/search"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view/search/mocks"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/table"
)

// Keys and refs of the SoundCloud tracks the tests find.
const (
	// soundcloudKey is the key of the SoundCloud source.
	soundcloudKey = designtest.SoundCloudKey
	// previewRef is the track SoundCloud serves as a preview alone.
	previewRef = "soundcloud:tracks:902"
	// playsRef is a track SoundCloud plays in full.
	playsRef = "soundcloud:tracks:1"
)

// previewGone reports the preview as held back and every other track as playing in full.
func previewGone(_, ref string) sources.Availability {
	if ref == previewRef {
		return sources.PreviewOnly
	}

	return sources.Available
}

// heldState returns a search of SoundCloud that found the preview and then a track that plays,
// checked with gone, and with the controller and its calls deps gives.
func heldState(t *testing.T, gone func(key, ref string) sources.Availability, deps Deps) *State {
	t.Helper()

	found := sources.Results{Tracks: []sources.Track{
		{Source: soundcloudKey, Ref: previewRef, Title: "Teaser"},
		{Source: soundcloudKey, Ref: playsRef, Title: "Night Drive"},
	}}

	deps.Gone = gone
	s := newStateWith(t, []search.Participant{{
		Searcher: &designtest.Searcher{Reply: designtest.AnswerWith(0, found, nil)}, Key: soundcloudKey,
		Name: "SoundCloud", InSearch: true,
	}}, deps)
	s.Resize(30)
	require.NotNil(t, s.setQuery("night"))
	s.tick(tickMsg{gen: s.gen})
	s.answer(&answerMsg{key: soundcloudKey, answer: search.Answer{Results: found}, gen: s.gen})

	return s
}

// TestSearchCursorSkipsHeldBack covers where the cursor starts: on the first row that plays in
// full, past a first track SoundCloud serves as a preview alone, and on the first row when no row
// plays.
func TestSearchCursorSkipsHeldBack(t *testing.T) {
	t.Parallel()

	s := heldState(t, previewGone, Deps{})

	track, ok := s.FocusedTrack()
	require.True(t, ok)
	assert.Equal(t, "Night Drive", track.Title, "the cursor starts past the preview")

	s.deps.Gone = func(string, string) sources.Availability { return sources.Unavailable }

	track, ok = s.FocusedTrack()
	require.True(t, ok)
	assert.Equal(t, "Teaser", track.Title, "with no row that plays, the cursor starts on the first")
}

// TestSearchEnterHeldBack covers enter and a on a search's track the source serves as a preview
// alone: neither plays nor queues it, as on an unavailable one, while a track that plays does.
func TestSearchEnterHeldBack(t *testing.T) {
	t.Parallel()

	ctrl := mocks.NewMockControls(t)
	ctrl.EXPECT().Play(mock.Anything, mock.Anything, 0).Return(nil).Once()

	s := heldState(t, previewGone, Deps{Ctrl: ctrl, Call: callNow(t)})
	s.cursor = rowKey{key: soundcloudKey, kind: kindTrack, index: 0}

	assert.Nil(t, s.enter(), "enter on a preview plays nothing")
	assert.Nil(t, s.add(), "a on a preview queues nothing")

	s.cursor.index = 1
	assert.Nil(t, run(t, s.enter()), "enter on a track that plays plays it")
}

// TestHeldBackText covers what a track's row shows at its right: its length alone for a track
// that plays, unavailable in place of the length for a video, and the length beside why for any
// other source's track.
func TestHeldBackText(t *testing.T) {
	t.Parallel()

	track := sources.Track{Source: soundcloudKey, Ref: previewRef, Duration: designtest.MinSec(5, 29)}

	length, label, held := heldBackText(&track, sources.Available)
	assert.Equal(t, "5:29", length)
	assert.Empty(t, label)
	assert.False(t, held)

	length, label, held = heldBackText(&track, sources.PreviewOnly)
	assert.Equal(t, "5:29", length)
	assert.Equal(t, sources.PreviewOnly.String(), label)
	assert.True(t, held)

	video := sources.Track{Source: designtest.YouTubeKey, Ref: "v1", Duration: designtest.MinSec(5, 29)}

	length, label, held = heldBackText(&video, sources.Unavailable)
	assert.Equal(t, table.Unavailable, length)
	assert.Empty(t, label)
	assert.True(t, held)
}
