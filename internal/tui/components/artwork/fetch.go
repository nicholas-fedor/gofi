// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package artwork

import (
	"context"
	"errors"
	"image"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/components/artwork/graphics"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// Want is one art tile the frame shows: an album, the tile's size, and the panel behind it.
type Want struct {
	// Source is the key of the album's source.
	Source string
	// Album is the album's Ref, or "" when unknown.
	Album string
	// BG is the color token of the panel behind the tile.
	BG theme.Token
	// Size is the tile's size.
	Size TileSize
	// Sized asks for the cover as the art cache keeps it at the tile's own size, as a view that
	// shows many covers at once does. Otherwise the tile is drawn from the album's whole cover,
	// which the desktop's media controls show too.
	Sized bool
	// Ahead marks a tile the frame does not show yet, such as a card a scroll would bring into
	// view. Its cover loads once the covers of the tiles the frame shows have, and it follows
	// those tiles in the frame's list.
	Ahead bool
}

// loading is one load of a tile whose outcome has not arrived.
type loading struct {
	// cancel ends the load, as when a frame no longer shows the tile.
	cancel context.CancelFunc
	// serial tells the load from another load of the same tile.
	serial uint64
}

// coverMsg delivers a tile a load drew in cells or as sixel, or why it drew none.
type coverMsg struct {
	// err is why the cover could not be loaded, or nil.
	err error
	// tile is the drawn cover, or nil when err is set.
	tile *Tile
	// key names the tile.
	key tileKey
	// gen is the generation the load ran in.
	gen uint64
	// serial is the load's number among the loads started.
	serial uint64
	// image is the ID the load took for a kitty graphics image, or 0 for cells.
	image graphics.ID
}

// upload is a tile a load drew as a kitty graphics image. A load returns it to the program as a
// raw message. The program writes the sequence the message prints as, and then passes the message
// to the update loop. That order gives the terminal the image before any frame draws the tile's
// cells. The terminal finds a picture's image as it draws the picture's cells, and cells drawn
// before the image arrives remain empty.
type upload struct {
	// tile is the drawn cover.
	tile *Tile
	// sequence is the kitty graphics sequence that sends the image.
	sequence string
	// key names the tile.
	key tileKey
	// gen is the generation the load ran in.
	gen uint64
	// serial is the load's number among the loads started.
	serial uint64
}

// coverRetryWait is how long an album whose cover failed to load waits before its tiles try
// again, so a server that is down is not asked on every frame.
const coverRetryWait = 30 * time.Second

// Fetch loads the covers of the art tiles a frame shows, each from its album's source. It skips
// the tiles that are drawn or loading. It skips the tiles waiting to try again after a failure.
// A source that fetches no covers keeps the placeholder. A theme that changed starts a new
// generation of loads first. The tiles on screen are marked as used most recently, which makes
// the memo keep them. A tile that was loading and that the frame no longer shows stops loading. A
// tile the frame does not show yet waits for the loads of the tiles it shows. An artwork that
// loads no covers loads nothing.
//
// Parameters:
//   - th: the theme the screen is painted in, whose colors the panels behind the tiles take.
//   - wanted: the tiles the frame shows.
//   - fetcher: returns the covers of a source by its key, or nil for a source the TUI does not
//     list or one that fetches no covers.
//
// Returns:
//   - tea.Cmd: one command per cover to load, and the deletes of the images the memo dropped,
//     or nil.
func (a *Artwork) Fetch(th *theme.Theme, wanted []Want, fetcher func(key string) source.ArtFetcher) tea.Cmd {
	if !a.Loads() {
		return nil
	}

	a.follow(th)
	a.memo.bound(len(wanted))

	var (
		cmds []tea.Cmd
		// showing counts the loads of the tiles the frame shows.
		showing int
	)

	shown := make(map[tileKey]struct{}, len(wanted))

	for _, want := range wanted {
		key, ok := a.key(want.Source, want.Album, want.Size, th.Color(want.BG))
		if !ok {
			continue
		}

		shown[key] = struct{}{}

		if want.Ahead && showing > 0 {
			a.memo.touch(key)

			continue
		}

		cmd, loading := a.request(key, &want, fetcher)
		if loading && !want.Ahead {
			showing++
		}

		cmds = append(cmds, cmd)
	}

	a.keepLoading(shown)

	return tea.Batch(append(cmds, a.release())...)
}

// String returns the sequence the program writes to the terminal.
//
// Returns:
//   - string: the kitty graphics sequence.
func (u upload) String() string {
	return u.sequence
}

// keepLoading ends the loads of the tiles a frame no longer shows, as after a scroll. Their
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

// land keeps the tile a load drew in cells or as sixel. It remembers an album without a cover as
// having none to show, so the album is not loaded again while the memo keeps it. A load that
// failed for another reason keeps nothing and is logged, and the album waits 30 seconds before
// its tiles try again. A tile of an older generation is dropped, and so is the outcome of a load
// the frame stopped waiting for. The image ID of a tile that is not kept goes back to the pool.
//
// Parameters:
//   - msg: the load's outcome.
//
// Returns:
//   - bool: whether the outcome was taken in, false for a stale one.
func (a *Artwork) land(msg *coverMsg) bool {
	if msg.gen != a.gen {
		a.images.free(msg.image)

		return false
	}

	if !a.landed(msg.key, msg.serial) {
		a.images.free(msg.image)

		return true
	}

	album := coverAlbum{source: msg.key.source, album: msg.key.album}
	if msg.err != nil && !errors.Is(msg.err, source.ErrNoArt) {
		a.images.free(msg.image)

		a.waits[album] = a.now().Add(coverRetryWait)

		a.log.Debug().Err(msg.err).Str("source", msg.key.source).Msg("could not load a cover")

		return true
	}

	delete(a.waits, album)

	if msg.tile == nil {
		a.images.free(msg.image)
	}

	a.memo.put(msg.key, msg.tile)

	return true
}

// landed ends the wait for a load whose outcome has arrived.
//
// Parameters:
//   - key: the tile.
//   - serial: the load's number.
//
// Returns:
//   - bool: whether the frame still waited for this load of the tile.
func (a *Artwork) landed(key tileKey, serial uint64) bool {
	flight, ok := a.pending[key]
	if !ok || flight.serial != serial {
		return false
	}

	flight.cancel()

	delete(a.pending, key)

	return true
}

// request starts the load of a tile's cover. It starts none for a tile that is drawn or loading,
// for one waiting to try again after a failure, or for one whose source fetches no covers. A
// drawn tile is marked as used most recently.
//
// Parameters:
//   - key: the tile.
//   - want: the tile as the frame lists it.
//   - fetcher: returns the covers of a source by its key, or nil.
//
// Returns:
//   - tea.Cmd: the load, or nil.
//   - bool: whether the tile's cover is loading.
func (a *Artwork) request(key tileKey, want *Want, fetcher func(key string) source.ArtFetcher) (tea.Cmd, bool) {
	if _, ok := a.pending[key]; ok {
		return nil, true
	}

	if a.memo.touch(key) || a.waiting(key) {
		return nil, false
	}

	src := fetcher(want.Source)
	if src == nil {
		return nil, false
	}

	var size image.Point

	if want.Sized {
		size = key.picture()
	}

	cmd := a.load(key, src, size)

	return cmd, cmd != nil
}

// written takes in what the program wrote to the terminal, when it is a tile's kitty graphics
// image or the control icons' images.
//
// Parameters:
//   - msg: what the program wrote.
//
// Returns:
//   - tea.Cmd: the deletes of the images that are no longer drawn, or nil.
//   - bool: whether it was one of the covers' own writes.
func (a *Artwork) written(msg tea.RawMsg) (tea.Cmd, bool) {
	switch sent := msg.Msg.(type) {
	case upload:
		a.show(&sent)

		return nil, true
	case iconsUpload:
		return a.showIcons(sent), true
	default:
		return nil, false
	}
}

// show keeps a tile whose kitty graphics image the program has written to the terminal, for the
// next frame to draw. The terminal has the image even when the frame has stopped waiting for the
// tile, so the tile is kept either way. The image of a tile of an older generation is deleted
// from the terminal.
//
// Parameters:
//   - sent: the tile and its image.
func (a *Artwork) show(sent *upload) {
	if sent.gen != a.gen {
		a.images.drop(sent.tile.image)

		return
	}

	a.landed(sent.key, sent.serial)

	delete(a.waits, coverAlbum{source: sent.key.source, album: sent.key.album})

	a.memo.put(sent.key, sent.tile)
}

// load starts loading one tile under the current generation, marking it in flight. The command
// loads the cover and draws it at the tile's size, outside the update loop. A tile drawn as a
// kitty graphics image comes back as a raw message, which the program writes to the terminal
// before it passes the message to the update loop.
//
// Parameters:
//   - key: the tile, from key.
//   - src: the album's source.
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

// waiting reports whether an album's cover failed to load too recently to try again, and
// forgets the failure once the wait is over.
//
// Parameters:
//   - key: a tile of the album.
//
// Returns:
//   - bool: whether the album's tiles wait.
func (a *Artwork) waiting(key tileKey) bool {
	album := coverAlbum{source: key.source, album: key.album}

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
