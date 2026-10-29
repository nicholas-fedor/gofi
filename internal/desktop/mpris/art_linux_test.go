// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build linux

package mpris

import (
	"sync/atomic"
	"testing"

	"github.com/godbus/dbus/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback"
)

// coverPath is where the fake finder says the art cache keeps the cover of Miles Davis's Kind
// of Blue.
const coverPath = "/cache/gofi/art/cover one.png"

// coverAlbum is the album ref whose cover the fake finder knows.
const coverAlbum = "Miles Davis\x1fKind of Blue"

// finder returns a cover finder that knows the file of one local album's cover, and records the
// albums it is asked about.
//
// Parameters:
//   - asked: receives each source and album asked about.
//
// Returns:
//   - ArtFinder: the finder.
func finder(asked *[]string) ArtFinder {
	return func(source, album string) (string, bool) {
		*asked = append(*asked, source+"/"+album)

		return coverPath, source == "local" && album == coverAlbum
	}
}

// withAlbum returns the snapshot of one local song, playing from its start, with its entry's
// album ref set.
//
// Parameters:
//   - ref: the album ref.
//
// Returns:
//   - *playback.State: the snapshot.
func withAlbum(ref string) *playback.State {
	st := song(playback.StatusPlaying, 0)
	st.Queue[0].Item.AlbumRef = ref

	return st
}

// TestArtURL covers the cover's file URL. It is the escaped file URL of the file the finder
// names for the current entry's album. There is no URL without a finder, a current entry, an
// album ref, a kept cover or an absolute path.
func TestArtURL(t *testing.T) {
	t.Parallel()

	nothing := song(playback.StatusStopped, 0)
	nothing.Current = 0

	relative := ArtFinder(func(string, string) (string, bool) { return "cover.png", true })

	// tests lists each snapshot and finder, and the URL they give.
	tests := []struct {
		// st is the snapshot.
		st *playback.State
		// find is the finder, or nil.
		find ArtFinder
		// name names the case.
		name string
		// want is the URL, or "" for none.
		want string
		// ok is whether a URL comes back.
		ok bool
	}{
		{
			name: "kept cover", st: withAlbum(coverAlbum), find: finder(new([]string)),
			want: "file:///cache/gofi/art/cover%20one.png", ok: true,
		},
		{name: "no finder", st: withAlbum(coverAlbum), find: nil, want: "", ok: false},
		{name: "nothing current", st: nothing, find: finder(new([]string)), want: "", ok: false},
		{name: "no album ref", st: withAlbum(""), find: finder(new([]string)), want: "", ok: false},
		{name: "cover not kept", st: withAlbum("Miles Davis\x1fBitches Brew"), find: finder(new([]string))},
		{name: "relative path", st: withAlbum(coverAlbum), find: relative, want: "", ok: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			link, ok := artURL(tt.st, tt.find)
			assert.Equal(t, tt.ok, ok)
			assert.Equal(t, tt.want, link)
		})
	}
}

// TestPlayerArt covers the player properties clients read:
//   - the metadata names the cover's file once the art cache keeps it.
//   - every other property stays as the snapshot gives it.
//   - an entry without a kept cover, such as a radio station, has metadata without one.
func TestPlayerArt(t *testing.T) {
	t.Parallel()

	var asked []string

	srv := &server{art: finder(&asked), latest: atomic.Pointer[playback.State]{}}
	st := withAlbum(coverAlbum)
	srv.latest.Store(st)

	props, dbusErr := srv.props(ifacePlayer)
	require.Nil(t, dbusErr)

	meta, ok := props[propMetadata].Value().(map[string]dbus.Variant)
	require.True(t, ok)
	assert.Equal(t, "file:///cache/gofi/art/cover%20one.png", meta[propArtURL].Value())
	assert.Equal(t, "So What", meta["xesam:title"].Value(), "the rest of the metadata stays")
	assert.Equal(t, []string{"local/" + coverAlbum}, asked)

	plain := playerProps(st)
	delete(plain, propMetadata)
	delete(props, propMetadata)
	assert.Equal(t, plain, props, "the other properties stay as the snapshot gives them")

	radio := withAlbum("")
	radio.Queue[0].Item.Source = "radio"

	assert.Equal(t, playerProps(radio), srv.player(radio), "a station has no cover")
}
