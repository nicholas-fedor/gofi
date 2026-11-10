// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package stations

import (
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library/stations/directory"
)

// TestListed covers what a station the directory lists adds with:
//   - its genre, from its first two tags.
//   - its country, codec, bitrate, homepage and UUID.
//   - the resolved stream, preferred.
//   - its bitrate varying, for HLS and FLAC streams.
func TestListed(t *testing.T) {
	t.Parallel()

	entry, details := Listed(&directory.Station{
		UUID: fipUUID, Name: " FIP ", URL: "https://fip.example/fip.pls", ResolvedURL: "https://fip.example/fip.aac",
		Homepage: "https://www.radiofrance.fr/fip", Favicon: "", CountryCode: "FR", Codec: "AAC+",
		Tags: []string{"jazz", "eclectic", "world"}, Languages: nil, Bitrate: 192, Votes: 0, ClickCount: 0,
		HLS: false, LastCheckOK: true,
	})
	assert.Equal(t, Entry{Name: "FIP", URL: "https://fip.example/fip.aac"}, entry)
	assert.Equal(t, Details{
		Genre: "jazz / eclectic", Country: "FR", Codec: "AAC", Homepage: "https://www.radiofrance.fr/fip",
		UUID: fipUUID, Kbps: 192, Variable: false,
	}, details)

	_, flac := Listed(&directory.Station{Codec: "FLAC", Bitrate: 900, Tags: []string{"eclectic"}})
	assert.Equal(t, "FLAC", flac.Codec)
	assert.Equal(t, "eclectic", flac.Genre)
	assert.True(t, flac.Variable)

	_, hls := Listed(&directory.Station{Codec: "AAC", HLS: true})
	assert.True(t, hls.Variable)
}

// TestListedLeavesOut covers what gofi would refuse being left unknown, so the station still
// adds:
//   - a long name, cut to fit.
//   - a country code that is not two letters.
//   - a codec gofi does not know.
//   - a homepage that is not a web address.
//   - a bitrate out of range.
//   - no resolved stream.
func TestListedLeavesOut(t *testing.T) {
	t.Parallel()

	long := strings.Repeat("Radio é ", 60)

	entry, details := Listed(&directory.Station{
		UUID: fipUUID, Name: long, URL: "https://radio.example/stream", ResolvedURL: "",
		Homepage: "www.radio.example", CountryCode: "USA", Codec: "UNKNOWN", Tags: nil, Bitrate: 5_000_000,
	})
	assert.Equal(t, maxName, utf8.RuneCountInString(entry.Name))
	assert.True(t, strings.HasPrefix(long, entry.Name))
	assert.Equal(t, "https://radio.example/stream", entry.URL)
	assert.Equal(t, Details{
		Genre: "", Country: "", Codec: "", Homepage: "", UUID: fipUUID, Kbps: 0, Variable: false,
	}, details)

	db := openStore(t)

	added, err := NewLibrary(db).AddStation(t.Context(), entry.Name, entry.URL, details)
	require.NoError(t, err, "a station the directory lists adds")
	assert.Equal(t, fipUUID, added.UUID)
}

// TestCodecOf covers the codecs the directory names, labeled as gofi labels a stream's codec.
func TestCodecOf(t *testing.T) {
	t.Parallel()

	tests := map[string]string{
		"MP3": "MP3", "mp3": "MP3", "AAC": "AAC", "AAC+": "AAC", "OGG": "VORBIS", "FLAC": "FLAC",
		"OPUS": "OPUS", "AAC,H.264": "AAC", "UNKNOWN": "", "": "", "  ": "", "../mp3": "", "WMA PRO": "",
	}

	for codec, want := range tests {
		assert.Equal(t, want, codecOf(codec), codec)
	}
}

// TestFindURL covers finding a station by its stream URL. It finds the first station added with
// it. A URL no station has gives an error that leaves the URL out.
func TestFindURL(t *testing.T) {
	t.Parallel()

	db := openStore(t)
	ctx := t.Context()

	first, err := NewLibrary(db).AddStation(ctx, "Groove Salad", "https://ice.somafm.com/groovesalad-128-mp3", Details{})
	require.NoError(t, err)

	_, err = NewLibrary(db).AddStation(ctx, "Groove Salad Again", "https://ice.somafm.com/groovesalad-128-mp3", Details{})
	require.NoError(t, err)

	found, err := FindURL(ctx, db, "https://ice.somafm.com/groovesalad-128-mp3")
	require.NoError(t, err)
	assert.Equal(t, first, found, "the station added first")

	_, err = FindURL(ctx, db, "https://radio.example/live?token=secret")
	require.ErrorIs(t, err, ErrNotAdded)
	assert.NotContains(t, err.Error(), "secret")
}

// TestFindID covers finding a station by its ID, as a play names it:
//   - a station the user keeps.
//   - an ID no station has.
//   - a ref that is no ID.
//   - no database.
func TestFindID(t *testing.T) {
	t.Parallel()

	db := openStore(t)
	ctx := t.Context()

	added, err := NewLibrary(db).AddStation(ctx, "NTS Radio 1", "https://nts.example/1", Details{})
	require.NoError(t, err)

	found, err := FindID(ctx, db, strconv.FormatInt(added.ID, 10))
	require.NoError(t, err)
	assert.Equal(t, added, found)

	_, err = FindID(ctx, db, "99")
	require.ErrorIs(t, err, ErrGone)

	_, err = FindID(ctx, db, "nts")
	require.ErrorIs(t, err, ErrGone)

	_, err = FindID(ctx, nil, "1")
	require.ErrorIs(t, err, ErrGone, "no database keeps no station")
}
