// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/sources"
)

// TestLinkHolder covers the holder of the source that plays links: it holds the first source
// offered and keeps it, takes no nil source, and a nil holder holds nothing.
func TestLinkHolder(t *testing.T) {
	t.Parallel()

	first, second := fakeLinker{start: 1}, fakeLinker{start: 2}

	holder := newLinkHolder(nil)
	assert.Nil(t, holder.current())

	holder.offer(nil)
	assert.Nil(t, holder.current(), "a nil source is not taken")

	holder.offer(first)
	holder.offer(second)
	assert.Equal(t, first, holder.current(), "the first source keeps the links")

	var none *linkHolder

	none.offer(first)
	assert.Nil(t, none.current())
}

// TestLinkHolderLinks covers the links a remote command plays: every link's tracks, in order,
// from the start the first one names, and the failures: no YouTube source, and a link that does
// not read.
func TestLinkHolderLinks(t *testing.T) {
	t.Parallel()

	tracks := []sources.Track{
		{Source: "youtube:4", Ref: "nTR4o5Qy9dk", Title: "Night Drive", AlbumRef: "nTR4o5Qy9dk", Duration: time.Minute},
		{Source: "youtube:4", Ref: "Hw7-lights0", Title: "Highway Lights"},
	}

	holder := newLinkHolder(fakeLinker{err: nil, tracks: tracks, start: 1})

	items, start, err := holder.Links(t.Context(), []string{"https://a", "https://b"})
	require.NoError(t, err)
	assert.Equal(t, 1, start)
	require.Len(t, items, 4)
	assert.Equal(t, tracks[0].Item(), items[0])
	assert.Equal(t, "Hw7-lights0", items[3].Ref)

	_, _, err = (*linkHolder)(nil).Links(t.Context(), []string{"https://a"})
	require.ErrorIs(t, err, errNoLinks)

	_, _, err = newLinkHolder(nil).Links(t.Context(), []string{"https://a"})
	require.ErrorIs(t, err, errNoLinks)

	broken := errors.New("not a YouTube link")

	_, _, err = newLinkHolder(fakeLinker{err: broken}).Links(t.Context(), []string{"https://a"})
	require.ErrorIs(t, err, broken)
}
