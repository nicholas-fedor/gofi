// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package albumdetail

import (
	"context"
	"errors"
	"slices"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/paging"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view/albumdetail/mocks"
)

// report is an outcome a source set was told about.
type report struct {
	// err is the outcome.
	err error
	// key is the source's key.
	key string
	// gen is the generation of the call.
	gen uint64
}

// fakeLineup is a source set with a generation the test sets, which records the outcomes it is
// told about.
type fakeLineup struct {
	// ctx is the generation's context.
	ctx context.Context //nolint:containedctx // The fake hands out the generation's context.
	// reports records the outcomes, in order.
	reports []report
	// gen is the current generation.
	gen uint64
}

// failedMsg is what testCall delivers for a controller call that failed.
type failedMsg struct {
	// err is the failure.
	err error
}

// tracksBrowser is a source that lists the board album's tracks, or fails, and records the albums
// it was asked for.
type tracksBrowser struct {
	// err fails AlbumTracks when set.
	err error
	// tracks are the tracks AlbumTracks returns.
	tracks []media.Track
	// asked records the albums AlbumTracks was asked for, in order.
	asked []string
}

// errDetailGone is the failure the fake browser reports for an album the source cannot list.
var errDetailGone = errors.New("album gone")

// Generation returns the generation the test set.
func (l *fakeLineup) Generation() (context.Context, uint64) {
	return l.ctx, l.gen
}

// Report records an outcome.
func (l *fakeLineup) Report(gen uint64, key string, err error) {
	l.reports = append(l.reports, report{err: err, key: key, gen: gen})
}

// Albums lists nothing, since the album detail never asks for albums.
func (b *tracksBrowser) Albums(context.Context, media.AlbumQuery) (media.Page[media.Album], error) {
	return media.Page[media.Album]{}, nil
}

// AlbumTracks records the album and returns the tracks, or the failure, or the context's error
// once the context ends.
func (b *tracksBrowser) AlbumTracks(ctx context.Context, album string) ([]media.Track, error) {
	b.asked = append(b.asked, album)

	if err := ctx.Err(); err != nil {
		return nil, err
	}

	return slices.Clone(b.tracks), b.err
}

// testCall returns a caller that runs each controller call at once under the test's context, and
// delivers its failure as a failedMsg.
func testCall(t *testing.T) func(fn func(ctx context.Context) error) tea.Cmd {
	t.Helper()

	return func(fn func(ctx context.Context) error) tea.Cmd {
		return func() tea.Msg {
			err := fn(t.Context())
			if err != nil {
				return failedMsg{err: err}
			}

			return nil
		}
	}
}

// newDetail returns the album detail of the board's album under a source set in generation 1,
// driving ctrl, with no tracks loaded.
func newDetail(t *testing.T, ctrl Controls) (*State, *fakeLineup) {
	t.Helper()

	log := zerolog.Nop()
	lineup := &fakeLineup{ctx: t.Context(), reports: nil, gen: 1}
	album := designtest.DetailAlbum()

	return New(&album, Deps{Lineup: lineup, Ctrl: ctrl, Call: testCall(t), Log: &log}), lineup
}

// loaded returns the album detail of the board's album with its tracks landed in generation 1,
// the cursor on the first track, and room for rows tracks.
func loaded(t *testing.T, ctrl Controls, rows int) *State {
	t.Helper()

	s, _ := newDetail(t, ctrl)
	browser := &tracksBrowser{err: nil, tracks: designtest.DetailTracks(), asked: nil}

	_, ok := s.Update(s.Load(browser)())
	require.True(t, ok)
	require.True(t, s.list.Loaded)

	s.list.Rows = rows

	return s
}

// TestNew covers a new detail showing its album with no tracks, the cursor on the first track.
func TestNew(t *testing.T) {
	t.Parallel()

	s, _ := newDetail(t, mocks.NewMockControls(t))

	assert.Equal(t, designtest.DetailAlbum(), s.Album())
	assert.Empty(t, slices.Collect(s.Tracks()))
	assert.False(t, s.list.Loaded)
	assert.Equal(t, paging.Position{Cursor: 0, Offset: 0}, s.list.Pos)

	_, ok := s.Focused()
	assert.False(t, ok, "no track has loaded")
}

// TestLoad covers the request asking the album's source for its own Ref under the source set's
// generation, and dropping the tracks loaded so far until the answer lands.
func TestLoad(t *testing.T) {
	t.Parallel()

	s := loaded(t, mocks.NewMockControls(t), 15)
	s.list.Pos.Cursor = 4

	lineup, ok := s.deps.Lineup.(*fakeLineup)
	require.True(t, ok)

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	lineup.ctx, lineup.gen = ctx, 2 //nolint:fatcontext // The next generation runs under a context the test ended.
	browser := &tracksBrowser{err: nil, tracks: designtest.DetailTracks(), asked: nil}

	cmd := s.Load(browser)

	assert.False(t, s.list.Loaded, "the tracks loaded so far are dropped")
	assert.Empty(t, s.list.Tracks)
	assert.Equal(t, 0, s.list.Pos.Cursor)
	assert.Equal(t, uint64(2), s.list.Gen)

	msg, ok := cmd().(tracksMsg)
	require.True(t, ok)

	assert.Equal(t, []string{"mezzanine"}, browser.asked)
	require.ErrorIs(t, msg.err, context.Canceled, "the request runs under the generation's context")
	assert.Equal(t, sources.LocalKey, msg.key)
	assert.Equal(t, "mezzanine", msg.ref)
	assert.Equal(t, uint64(2), msg.gen)
}

// TestFocused covers the track under the cursor once the tracks load.
func TestFocused(t *testing.T) {
	t.Parallel()

	s := loaded(t, mocks.NewMockControls(t), 15)
	s.list.Pos.Cursor = designtest.DetailCursor

	track, ok := s.Focused()
	require.True(t, ok)
	assert.Equal(t, "Man Next Door", track.Title)
	assert.Equal(t, designtest.DetailCursor, s.Cursor())
	assert.Len(t, slices.Collect(s.Tracks()), len(designtest.DetailTracks()))
}

// TestResize covers resize fitting the track rows to the panel height, scrolling the cursor back
// into view, and showing every track once a taller panel fits them all.
func TestResize(t *testing.T) {
	t.Parallel()

	s := loaded(t, mocks.NewMockControls(t), 15)
	s.list.Pos.Cursor = 10

	s.Resize(17)

	assert.Equal(t, 3, s.list.Rows)
	assert.Equal(t, paging.Position{Cursor: 10, Offset: 8}, s.list.Pos)

	s.Resize(29)

	assert.Equal(t, 15, s.list.Rows)
	assert.Equal(t, paging.Position{Cursor: 10, Offset: 0}, s.list.Pos, "a panel that fits every track shows them all")
}
