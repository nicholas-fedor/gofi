// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package artwork

import (
	"errors"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/components/artwork/graphics"
)

// coverMsg delivers a tile a load drew in cells or as a painted image, or why it drew none.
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

// upload is a tile a load drew as a kitty graphics image.
//
// A load returns it to the program as a raw message. The program writes the sequence the message
// prints as, and then passes the message to the update loop.
//
// That order gives the terminal the image before any frame draws the tile's cells. The terminal
// finds a picture's image as it draws the picture's cells, and cells drawn before the image arrives
// remain empty.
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

// String returns the sequence the program writes to the terminal.
//
// Returns:
//   - string: the kitty graphics sequence.
func (u upload) String() string {
	return u.sequence
}

// land keeps the tile a load drew in cells or as a painted image.
//
// It remembers an album without a cover as having none to show, so the album is not loaded again
// while the memo keeps it.
//
// A load that failed for another reason keeps nothing and is logged, and the album waits 30 seconds
// before its tiles try again.
//
// A tile of an older generation is dropped, and so is the outcome of a load the frame stopped
// waiting for. The image ID of a tile that is not kept goes back to the pool.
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

// show keeps a tile whose kitty graphics image the program has written to the terminal, for the
// next frame to draw.
//
// The terminal has the image even when the frame has stopped waiting for the tile, so the tile is
// kept either way. The image of a tile of an older generation is deleted from the terminal.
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

// written takes in what the program wrote to the terminal, when it is a tile's kitty graphics image
// or the control icons' images.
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
