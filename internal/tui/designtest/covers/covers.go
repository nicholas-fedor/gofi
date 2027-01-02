// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package covers

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"strings"
	"testing"
	"time"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/audio/output"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/playback/replaygain"
	"github.com/nicholas-fedor/gofi/internal/playback/sleep"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/mocks"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
)

// Loader is a cover loader that serves covers from memory and records what it is asked.
//
// It records the source each load was given and the error of its context along with each load.
type Loader struct {
	// Err fails every load when set.
	Err error
	// Covers holds the covers by album ref, and an album without one has no cover.
	Covers map[string]image.Image
	// Loads records each load as its source key, a slash, and its album ref, in order.
	Loads []string
	// Srcs records the fetcher each load was given, in order.
	Srcs []source.ArtFetcher
	// Origins records the origin each load was given, in order.
	Origins []source.Origin
	// CtxErrs records the error of each load's context when it ran, in order.
	CtxErrs []error
	// Sizes records the picture in pixels each load asked for, or the zero point for the whole
	// cover, in order.
	Sizes []image.Point
	// Pictures records each call for a cover's PNG file as its source key, a slash, and its album
	// ref, in order.
	Pictures []string
}

// Album refs the cover tests play and list.
const (
	// CoverRef is the ref of Massive Attack's Mezzanine, whose cover [Known] knows.
	CoverRef = "Massive Attack\x1fMezzanine"
	// BareRef is the ref of Massive Attack's Blue Lines, which has no cover.
	BareRef = "Massive Attack\x1fBlue Lines"
)

// Load records the call and returns the album's cover.
//
// Parameters:
//   - ctx: the context, whose error is recorded and returned.
//   - src: the album's source.
//   - from: the origin of the album's source.
//   - album: the album's ref.
//   - size: the side in pixels the cover is asked for.
//
// Returns:
//   - [image.Image]: the cover.
//   - error: the context's error, Err, or [source.ErrNoArt] for an album without a cover.
func (f *Loader) Load(
	ctx context.Context, src source.ArtFetcher, from source.Origin, album string, size image.Point,
) (image.Image, error) {
	f.Loads = append(f.Loads, from.Key+"/"+album)
	f.Origins = append(f.Origins, from)
	f.Sizes = append(f.Sizes, size)
	f.Srcs = append(f.Srcs, src)
	f.CtxErrs = append(f.CtxErrs, ctx.Err())

	err := ctx.Err()
	if err != nil {
		return nil, err //nolint:wrapcheck // The fake hands back the context's end, as a loader does.
	}

	if f.Err != nil {
		return nil, f.Err
	}

	img, ok := f.Covers[album]
	if !ok {
		return nil, source.ErrNoArt
	}

	return img, nil
}

// Picture returns an album's cover as a PNG file, whatever the size asked for, and records the
// call. A caller that needs the file at the picture's own size loads the pixels when it is not.
//
// Parameters:
//   - ctx: ends the call.
//   - from: the origin of the album's source.
//   - album: the album's ref.
//
// Returns:
//   - []byte: the cover as a PNG file.
//   - error: the loader's failure, ctx's end, or [source.ErrNoArt] for an album without a cover.
func (f *Loader) Picture(
	ctx context.Context, _ source.ArtFetcher, from source.Origin, album string, _ image.Point,
) ([]byte, error) {
	f.Pictures = append(f.Pictures, from.Key+"/"+album)

	err := ctx.Err()
	if err != nil {
		return nil, err //nolint:wrapcheck // The fake hands back the context's end, as a loader does.
	}

	if f.Err != nil {
		return nil, f.Err
	}

	img, ok := f.Covers[album]
	if !ok {
		return nil, source.ErrNoArt
	}

	var file bytes.Buffer

	err = png.Encode(&file, img)
	if err != nil {
		return nil, fmt.Errorf("encode cover: %w", err)
	}

	return file.Bytes(), nil
}

// Known returns a loader that knows the cover of Massive Attack's Mezzanine.
//
// The cover is the one [Quadrants] returns.
//
// Returns:
//   - *Loader: the loader.
func Known() *Loader {
	return &Loader{
		Err: nil, Covers: map[string]image.Image{CoverRef: Quadrants()}, Loads: nil, Srcs: nil, Origins: nil,
		CtxErrs: nil, Sizes: nil, Pictures: nil,
	}
}

// Albums returns Mezzanine, Blue Lines, and fillers, each from the local files.
//
// [Known] knows the cover of Mezzanine, and Blue Lines has none. A grid of them then has a cover,
// an album without one, and fillers.
//
// Parameters:
//   - fillers: how many filler albums follow the first two.
//
// Returns:
//   - []catalog.Album: the albums.
//
//nolint:mnd // The years are the albums' data.
func Albums(fillers int) []catalog.Album {
	albums := make([]catalog.Album, 0, 2+fillers)

	albums = append(albums,
		catalog.Album{
			Added: time.Time{}, Source: source.LocalKey, Ref: CoverRef, Title: "Mezzanine", SortTitle: "",
			Artist:    "Massive Attack",
			ArtistRef: "", Genre: "", Year: 1998, Tracks: 0, Duration: 0,
		},
		catalog.Album{
			Added: time.Time{}, Source: source.LocalKey, Ref: BareRef, Title: "Blue Lines", SortTitle: "",
			Artist:    "Massive Attack",
			ArtistRef: "", Genre: "", Year: 1991, Tracks: 0, Duration: 0,
		},
	)

	for i := range fillers {
		albums = append(albums, catalog.Album{
			Added: time.Time{}, Source: source.LocalKey, Ref: "Filler\x1f" + strings.Repeat("x", i+1), Title: "Filler",
			SortTitle: "",
			Artist:    "Filler", ArtistRef: "", Genre: "", Year: 0, Tracks: 0, Duration: 0,
		})
	}

	return albums
}

// Source returns the local files as a source that lists albums and fetches their covers.
//
// It fetches through a mock fetcher, which a [Loader] never calls.
//
// Parameters:
//   - tb: the test, which checks the fetcher's calls.
//   - albums: the albums the source lists, most recently added first.
//
// Returns:
//   - source.Connection: the source.
func Source(tb testing.TB, albums []catalog.Album) source.Connection {
	tb.Helper()

	browser := &library.AlbumsBrowser{
		Err: nil, ByArtist: nil, Listing: albums, Tracks: nil, Queries: nil, AlbumCtxErrs: nil, Refs: nil,
		TrackCtxErrs: nil, Total: len(albums), FailFrom: 0, Slow: 0, Counted: false,
	}

	return source.Connection{
		Player: source.Player{}, Browser: browser, Artists: nil, Tracks: nil, Lists: nil, Searcher: nil, Link: nil,
		Editor: nil, Art: mocks.NewMockArtFetcher(tb), Avail: nil, File: nil,
		Genres: nil, Decades: nil, Refresh: nil, Mirror: nil, Stars: nil, Check: nil, Test: nil,
		ServiceStatus: nil, Err: nil,
		Key: source.LocalKey, LibraryRevision: 0, Name: "Local", Kind: source.LocalKey, Label: "",
		Host: "", Sorts: nil,
		Reversible: nil, ArtistSorts: nil, TrackSorts: nil, PlayCount: nil, Lyrics: nil, PlaylistSorts: nil,
		Paging:   catalog.Paging{Rows: 0, Local: false},
		Status:   source.StatusConnected,
		InSearch: true, PlaylistsOnly: false,
	}
}

// Quadrants returns a 32-pixel cover in four colors, one to a quarter.
//
// A tile of it differs cell by cell and shows where it was cropped and scaled.
//
// Returns:
//   - *[image.RGBA]: the cover.
//
//nolint:mnd // The colors are the cover's data.
func Quadrants() *image.RGBA {
	const side = 32

	colors := [2][2]color.RGBA{
		{{R: 0xE0, G: 0x11, B: 0x5F, A: 0xFF}, {R: 0x11, G: 0xE0, B: 0x5F, A: 0xFF}},
		{{R: 0x11, G: 0x5F, B: 0xE0, A: 0xFF}, {R: 0xE0, G: 0xC0, B: 0x11, A: 0xFF}},
	}

	img := image.NewRGBA(image.Rect(0, 0, side, side))

	for y := range side {
		for x := range side {
			img.SetRGBA(x, y, colors[y*2/side][x*2/side])
		}
	}

	return img
}

// Playing returns a playback state with Massive Attack's Angel current and playing.
//
// Parameters:
//   - key: the key of the track's source.
//   - album: the ref of the track's album, or "".
//
// Returns:
//   - playback.State: the state.
//
//nolint:mnd // The year, the length and the position are the track's data.
func Playing(key, album string) playback.State {
	length := 6*time.Minute + 19*time.Second

	return playback.State{
		Err: nil, StreamTitle: "", StreamArt: "", Stream: audio.Live{}, Gain: replaygain.Applied{},
		Queue: []queue.Entry{{ID: 1, Item: queue.Item{
			Source: key, Ref: "/music/Massive Attack/Mezzanine/01 Angel.flac", Title: "Angel",
			Artist: "Massive Attack", ArtistRef: "", Album: "Mezzanine", AlbumRef: album, Genre: "",
			From:   catalog.Origin{},
			Format: audio.Format{}, Gain: audio.Gain{}, Year: 1998, Disc: 0, Number: 0, TrackCount: 0,
			Duration: length,
		}}},
		Version: 0, QueueVersion: 0, Seeks: 0, Current: 1, Revision: 0,
		Position: time.Second, Duration: length, Volume: 1,
		Status: playback.StatusPlaying, Repeat: queue.RepeatOff, Shuffle: false, Muted: false, Reconnecting: false,
		Loading: false,
		Output:  output.Device{Backend: "", Format: "", SampleRate: 0},
		Sleep:   sleep.Timer{At: time.Time{}, TrackEnd: false},
	}
}
