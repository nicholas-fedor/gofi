// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package active

import (
	"bytes"
	"testing"
	"time"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/source"
	sourcemocks "github.com/nicholas-fedor/gofi/internal/source/mocks"
	"github.com/nicholas-fedor/gofi/internal/sourcelist"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/active/mocks"
)

// TestCountLocal covers the local files' count: none without local files or their browser, a
// count that fails reaching the log, and the counts the index reports tallied for the sidebar
// once the count lands.
func TestCountLocal(t *testing.T) {
	t.Parallel()

	run := ask.Under(t.Context())

	assert.Nil(t, NewSources(t.Context(), sourcelist.NewFollower(MockSources(t, 1))).CountLocal(run),
		"no local files")
	assert.Nil(t, NewSources(t.Context(), sourcelist.NewFollower([]source.Connection{
		trackSource(source.LocalKey, localName, nil),
	})).CountLocal(run), "local files without a browser")

	page := catalog.Page[catalog.Album]{Items: nil, Total: 46}

	files := sourcemocks.NewMockBrowser(t)
	files.EXPECT().Albums(mock.Anything, mock.Anything).Return(page, nil).Once()
	files.EXPECT().Albums(mock.Anything, mock.Anything).Return(catalog.Page[catalog.Album]{}, errUnreachable).Once()

	follower := sourcelist.NewFollower([]source.Connection{trackSource(source.LocalKey, localName, files)})
	sources := NewSources(t.Context(), follower)

	var out bytes.Buffer

	log := zerolog.New(&out)
	folders := mocks.NewMockFoldersView(t)

	cmd := sources.CountLocal(run)
	require.NotNil(t, cmd)
	require.True(t, sources.LandLibrary(cmd(), folders, &log))

	total, counted := follower.Tally(source.LocalKey, sourcelist.CountAlbums)
	assert.True(t, counted)
	assert.Equal(t, 46, total)

	cmd = sources.CountLocal(run)
	require.NotNil(t, cmd)
	assert.True(t, sources.LandLibrary(cmd(), folders, &log), "a failed count is the library's")
	assert.Contains(t, out.String(), "could not count the local files")

	total, _ = follower.Tally(source.LocalKey, sourcelist.CountAlbums)
	assert.Equal(t, 46, total, "a failed count keeps the count before it")
}

// TestLandLibraryFolders covers a scan's progress and the folders' watch reaching the Sources view,
// and any other message passing on.
func TestLandLibraryFolders(t *testing.T) {
	t.Parallel()

	log := zerolog.Nop()
	status := source.WatchStatus{PollEvery: time.Minute, Watching: false, Missing: true}

	folders := mocks.NewMockFoldersView(t)
	folders.EXPECT().Scan(true, 62).Once()
	folders.EXPECT().Watch(&status).Once()

	sources := NewSources(t.Context(), sourcelist.NewFollower(nil))

	assert.True(t, sources.LandLibrary(ask.ScanProgressMsg{Percent: 62, Running: true}, folders, &log))
	assert.True(t, sources.LandLibrary(ask.WatchMsg{Status: status}, folders, &log))
	assert.False(t, sources.LandLibrary(ask.LocalSearchMsg{On: true}, folders, &log))
}

// TestFollowLocalSearch covers search.local putting the music folders in search and leaving them
// out, and a change for a TUI without local files changing nothing.
func TestFollowLocalSearch(t *testing.T) {
	t.Parallel()

	follower := sourcelist.NewFollower([]source.Connection{trackSource(source.LocalKey, localName, nil)})
	sources := NewSources(t.Context(), follower)

	inSearch := func() bool {
		src, ok := follower.ByKey(source.LocalKey)
		require.True(t, ok)

		return src.InSearch
	}

	require.True(t, inSearch())

	sources.FollowLocalSearch(&ask.LocalSearchMsg{On: false})
	assert.False(t, inSearch())

	sources.FollowLocalSearch(&ask.LocalSearchMsg{On: true})
	assert.True(t, inSearch())

	NewSources(t.Context(), sourcelist.NewFollower(nil)).FollowLocalSearch(&ask.LocalSearchMsg{On: false})
}
