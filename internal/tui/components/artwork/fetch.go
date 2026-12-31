// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package artwork

import (
	"context"
	"image"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/components/artwork/graphics"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// Want is one art tile the frame shows, with its album, its size, and the panel behind it.
type Want struct {
	// Source is the key of the album's source.
	Source string
	// Album is the album's Ref, or "" when unknown.
	Album string
	// BG is the color token of the panel behind the tile.
	BG theme.Token
	// Size is the tile's size.
	Size TileSize
	// Sized asks for the cover as the art cache keeps it at the tile's own size, or else draws the
	// tile from the album's whole cover. The desktop's media controls show that cover too.
	Sized bool
	// Ahead marks a tile the frame does not show yet, such as a card a scroll would bring into
	// view. Its cover loads once the covers of the tiles the frame shows have, and it follows those
	// tiles in the frame's list.
	Ahead bool
}

// loading is one load of a tile whose outcome has not arrived.
type loading struct {
	// cancel ends the load, such as when a frame no longer shows the tile.
	cancel context.CancelFunc
	// serial tells the load from another load of the same tile.
	serial uint64
}

// artlessMsg reports that a source fetches no covers, for its tiles to be drawn again.
type artlessMsg struct{}

// coverRetryWait is how long an album whose cover failed to load waits before its tiles try again,
// so a server that is down is not asked on every frame.
const coverRetryWait = 30 * time.Second

// Fetch loads the covers of the art tiles a frame shows, each from its album's source. It skips the
// tiles that are drawn, loading, or waiting to try again after a failure. It draws the note's
// picture for the tiles without a cover.
//
// A theme that changed starts a new generation of loads first. The tiles on screen are marked as
// used most recently, which keeps them in the memo.
//
// A tile that was loading and that the frame no longer shows stops loading. A tile the frame does
// not show yet waits for the loads of the tiles it shows. An artwork that loads no covers loads
// nothing.
//
// Parameters:
//   - th: the theme the screen is painted in, whose colors the panels behind the tiles take.
//   - wanted: the tiles the frame shows.
//   - fetcher: returns the covers of a source by its key, or nil for a source the TUI does not list
//     or one that fetches no covers. It also returns the source's origin.
//
// Returns:
//   - tea.Cmd: one command per cover to load, and the deletes of the images the memo dropped, or
//     nil.
func (a *Artwork) Fetch(
	th *theme.Theme, wanted []Want, fetcher func(key string) (source.ArtFetcher, source.Origin),
) tea.Cmd {
	if !a.Loads() {
		return nil
	}

	a.follow(th)

	var (
		cmds []tea.Cmd
		// showing counts the loads of the tiles the frame shows.
		showing int
	)

	shown := make(map[tileKey]struct{}, len(wanted))

	for _, want := range wanted {
		src, from := fetcher(want.Source)

		// A source the fetcher does not know, such as a removed one, comes at revision 0. A revision only
		// rises, so the tiles do not go back to the covers of an earlier server.
		a.revisions[want.Source] = max(a.revisions[want.Source], from.Revision)

		key, ok := a.key(want.Source, want.Album, want.Size, th.Color(want.BG))
		if !ok {
			continue
		}

		shown[key] = struct{}{}

		if want.Ahead && showing > 0 {
			a.memo.touch(key)

			continue
		}

		cmd, loading := a.request(key, &want, src)
		if loading && !want.Ahead {
			showing++
		}

		cmds = append(cmds, cmd)

		if note, ok := a.noteKey(&key); ok && a.bare(&key) {
			shown[note] = struct{}{}

			cmds = append(cmds, a.requestNote(&note))
		}
	}

	a.memo.bound(len(shown))
	a.keepLoading(shown)

	return tea.Batch(append(cmds, a.release())...)
}

// foundArtless remembers a source that fetches no covers.
//
// Parameters:
//   - key: the source's key.
//
// Returns:
//   - tea.Cmd: the command that has the frame drawn again, or nil when it was known.
func (a *Artwork) foundArtless(key string) tea.Cmd {
	if a.artless[key] {
		return nil
	}

	a.artless[key] = true

	return func() tea.Msg { return artlessMsg{} }
}

// keepLoading ends the loads of the tiles a frame no longer shows, such as after a scroll. Their
// covers would be read from a file or a server for nothing.
//
// Parameters:
//   - shown: the tiles the frame shows.
func (a *Artwork) keepLoading(shown map[tileKey]struct{}) {
	for key, flight := range a.pending {
		if _, ok := shown[key]; ok {
			continue
		}

		flight.cancel()

		delete(a.pending, key)
	}
}

// request starts the load of a tile's cover. It starts none for a tile that is drawn or loading,
// for one waiting to try again after a failure, or for one without an album. A drawn tile is marked
// as used most recently. A source that fetches no covers is remembered until it does.
//
// Parameters:
//   - key: the tile.
//   - want: the tile as the frame lists it.
//   - src: the covers of the album's source, or nil.
//
// Returns:
//   - tea.Cmd: the load, the message that the source fetches no covers, or nil.
//   - bool: whether the tile's cover is loading.
func (a *Artwork) request(key tileKey, want *Want, src source.ArtFetcher) (tea.Cmd, bool) {
	if key.album == "" {
		return nil, false
	}

	if _, ok := a.pending[key]; ok {
		return nil, true
	}

	if a.memo.touch(key) || a.waiting(key) {
		return nil, false
	}

	if src == nil {
		return a.foundArtless(want.Source), false
	}

	delete(a.artless, want.Source)

	var size image.Point

	if want.Sized {
		size = key.picture()
	}

	cmd := a.load(key, src, size)

	return cmd, cmd != nil
}

// load starts loading one tile under the current generation.
//
// It marks it in flight. The command loads the cover and draws it at the tile's size, outside the
// update loop. A tile drawn as a kitty graphics image comes back as a raw message, which the
// program writes to the terminal before it passes the message to the update loop.
//
// Parameters:
//   - key: the tile, from key.
//   - src: the album's source, or nil for the note.
//   - size: the picture the cover is loaded for, in pixels, or the zero point for the album's
//     whole cover.
//
// Returns:
//   - tea.Cmd: the command, or nil when no image ID is free for a kitty graphics tile.
func (a *Artwork) load(key tileKey, src source.ArtFetcher, size image.Point) tea.Cmd {
	ctx, gen, loader, term := a.ctx, a.gen, a.loader, a.gfx.term

	var id graphics.ID

	if key.protocol == graphics.Kitty {
		id = a.images.take(key.profile)
		if id == 0 {
			return nil
		}
	}

	a.loads++

	ctx, cancel := context.WithCancel(ctx)
	serial := a.loads

	a.pending[key] = loading{cancel: cancel, serial: serial}

	return func() tea.Msg {
		tile, sequence, err := loadCover(ctx, loader, src, &key, size, id, term)
		if err != nil || sequence == "" {
			return coverMsg{err: err, tile: tile, key: key, gen: gen, serial: serial, image: id}
		}

		return tea.RawMsg{Msg: upload{tile: tile, sequence: sequence, key: key, gen: gen, serial: serial}}
	}
}

// waiting reports whether an album's cover failed to load too recently to try again, and forgets
// the failure once the wait is over.
//
// Parameters:
//   - key: a tile of the album.
//
// Returns:
//   - bool: whether the album's tiles wait.
func (a *Artwork) waiting(key tileKey) bool {
	album := coverAlbum{from: key.from, album: key.album}

	until, ok := a.waits[album]
	if !ok {
		return false
	}

	if a.now().Before(until) {
		return true
	}

	delete(a.waits, album)

	return false
}
