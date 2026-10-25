// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/playback"
)

// fakeLinker reads every link as the same tracks.
type fakeLinker struct {
	// err fails every link when set.
	err error
	// tracks are what every link names.
	tracks []media.Track
	// start is the index of the track to play first.
	start int
}

// Link returns the fake's tracks and start, or its error.
//
// Returns:
//   - []media.Track: the tracks.
//   - int: the start.
//   - error: err.
func (f fakeLinker) Link(context.Context, string) ([]media.Track, int, error) {
	return f.tracks, f.start, f.err
}

// TestLinkHolder covers the first source offered keeping the links, a nil source, which is not
// taken, and a nil holder, which holds nothing.
func TestLinkHolder(t *testing.T) {
	t.Parallel()

	first, second := fakeLinker{start: 1}, fakeLinker{start: 2}

	holder := NewLinkHolder()
	assert.Nil(t, holder.current())

	holder.hold(nil)
	holder.Offer(nil)
	assert.Nil(t, holder.current(), "a nil source is not taken")

	holder.hold(first)
	holder.hold(second)
	assert.Equal(t, first, holder.current(), "the first source keeps the links")

	src := New(nil, nil, "youtube:4")
	offered := NewLinkHolder()
	offered.Offer(src)
	assert.Same(t, src, offered.current())

	var none *LinkHolder

	none.hold(first)
	assert.Nil(t, none.current())
}

// TestLinkHolderLinks covers reading every link's tracks into queue items in order, with the
// start the first link names, and the failures: no holder or no source, and a link the source
// refuses.
func TestLinkHolderLinks(t *testing.T) {
	t.Parallel()

	tracks := []media.Track{
		{Source: "youtube:4", Ref: "nTR4o5Qy9dk", Title: "Night Drive", AlbumRef: "nTR4o5Qy9dk", Duration: time.Minute},
		{Source: "youtube:4", Ref: "Hw7-lights0", Title: "Highway Lights"},
	}

	holder := NewLinkHolder()
	holder.hold(fakeLinker{err: nil, tracks: tracks, start: 1})

	items, start, err := holder.Links(t.Context(), []string{"https://a", "https://b"})
	require.NoError(t, err)
	assert.Equal(t, 1, start)
	require.Len(t, items, 4)
	assert.Equal(t, playback.ItemOf(tracks[0]), items[0])
	assert.Equal(t, "Hw7-lights0", items[3].Ref)

	_, _, err = (*LinkHolder)(nil).Links(t.Context(), []string{"https://a"})
	require.ErrorIs(t, err, errNoLinks)

	_, _, err = NewLinkHolder().Links(t.Context(), []string{"https://a"})
	require.ErrorIs(t, err, errNoLinks)

	broken := errors.New("not a YouTube link")
	refusing := NewLinkHolder()
	refusing.hold(fakeLinker{err: broken})

	_, _, err = refusing.Links(t.Context(), []string{"https://a"})
	require.ErrorIs(t, err, broken)
}
