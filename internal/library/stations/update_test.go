// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package stations

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// ntsURL is the stream URL of the station the update tests change.
const ntsURL = "https://stream-relay-geo.ntslive.net/stream"

// ntsUUID is the radio-browser.info ID of the station the update tests change.
const ntsUUID = "961e6cac-0601-11e8-ae97-52543be04c81"

// fipUUID is the radio-browser ID of the station the tests add from the directory.
const fipUUID = "56f6bfc1-0b2c-4c7f-a7b4-1d6b2a0c3e01"

// TestUpdateKeepsTheStream covers a change of the name, the genre and the country alone:
//   - the change reads back through Find.
//   - the details the stream reported and the directory's ID stay.
//   - the old name finds no station.
//   - an emptied genre is unknown again.
//   - a logo given replaces the directory's, and an emptied one clears it.
func TestUpdateKeepsTheStream(t *testing.T) {
	t.Parallel()

	db := openStore(t)
	ctx := t.Context()

	added, err := NewLibrary(db).AddStation(ctx, "NTS 1", ntsURL, Details{
		Genre: "Eclectic", Country: "GB", Codec: "MP3", Homepage: "https://www.nts.live",
		Logo: "https://www.nts.live/listed.png", UUID: ntsUUID, Kbps: 256,
	})
	require.NoError(t, err)

	changed, err := NewLibrary(db).UpdateStation(ctx, "NTS 1", Change{
		Name: " NTS Radio 1 ", URL: ntsURL, Genre: "", Country: "uk", Logo: " https://www.nts.live/mine.png ",
	})
	require.NoError(t, err)

	assert.Equal(t, added.ID, changed.ID)
	assert.Equal(t, "NTS Radio 1", changed.Name, "names are trimmed")
	assert.Empty(t, changed.Genre, "an emptied genre is unknown")
	assert.Equal(t, "UK", changed.Country)
	assert.Equal(t, "MP3", changed.Codec, "the stream's details stay")
	assert.Equal(t, 256, changed.Kbps)
	assert.Equal(t, ntsUUID, changed.UUID, "the directory's ID stays with the stream")
	assert.Equal(t, "https://www.nts.live", changed.Homepage)
	assert.Equal(t, "https://www.nts.live/mine.png", changed.Logo, "the logo given replaces the listed one")

	cleared, err := NewLibrary(db).UpdateStation(ctx, "NTS Radio 1", Change{Name: "NTS Radio 1", URL: ntsURL})
	require.NoError(t, err)
	assert.Empty(t, cleared.Logo, "an emptied logo is cleared")

	_, err = Find(ctx, db, "NTS 1")
	require.ErrorIs(t, err, ErrNoStation)

	id, err := uuidOf(ctx, db, ntsURL)
	require.NoError(t, err)
	assert.Equal(t, ntsUUID, id)
}

// TestUpdateNewStream covers a change of the stream URL. The old stream's codec, bitrate and
// description and the directory's ID are forgotten, which leaves them for the new stream to fill.
// The homepage stays, and a play of the new stream tells the directory nothing.
func TestUpdateNewStream(t *testing.T) {
	t.Parallel()

	db := openStore(t)
	ctx := t.Context()

	_, err := NewLibrary(db).AddStation(ctx, "NTS Radio 1", ntsURL, Details{
		Genre: "Eclectic", Country: "GB", Codec: "MP3", Homepage: "https://www.nts.live", UUID: ntsUUID, Kbps: 256,
	})
	require.NoError(t, err)
	require.NoError(t, fill(ctx, db, ntsURL, grooveReport))

	changed, err := NewLibrary(db).UpdateStation(ctx, "NTS Radio 1", Change{
		Name: "NTS Radio 1", URL: ntsURL + "2", Genre: "Eclectic", Country: "GB",
	})
	require.NoError(t, err)

	assert.Equal(t, ntsURL+"2", changed.URL)
	assert.Equal(t, "Eclectic", changed.Genre)
	assert.Empty(t, changed.Codec, "the new stream reports its codec")
	assert.Zero(t, changed.Kbps)
	assert.Empty(t, changed.Description)
	assert.Empty(t, changed.UUID, "the new stream is not the directory's")
	assert.Equal(t, "https://www.nts.live", changed.Homepage)

	id, err := uuidOf(ctx, db, ntsURL+"2")
	require.NoError(t, err)
	assert.Empty(t, id)

	require.NoError(t, fill(ctx, db, ntsURL+"2", grooveReport))

	filled, err := Find(ctx, db, "NTS Radio 1")
	require.NoError(t, err)
	assert.Equal(t, "MP3", filled.Codec, "the new stream fills what was forgotten")
}

// TestUpdateRefusals covers the changes that are refused, none of which changes a station:
//   - a name no station has.
//   - a name another station has.
//   - a bad name, URL, genre, country or logo.
//   - a closed database.
func TestUpdateRefusals(t *testing.T) {
	t.Parallel()

	db := openStore(t)
	ctx := t.Context()

	_, err := NewLibrary(db).AddStation(ctx, "a", "http://radio.example/a", Details{})
	require.NoError(t, err)

	_, err = NewLibrary(db).AddStation(ctx, "b", "http://radio.example/b", Details{})
	require.NoError(t, err)

	// tests lists a change of station a and the error it ends in.
	tests := []struct {
		name   string
		change Change
		want   error
	}{
		{"taken name", Change{Name: "b", URL: "http://radio.example/a"}, ErrExists},
		{"empty name", Change{Name: " ", URL: "http://radio.example/a"}, errBadName},
		{"long name", Change{Name: strings.Repeat("x", maxName+1), URL: "http://radio.example/a"}, errBadName},
		{"bad URL", Change{Name: "a", URL: "ftp://radio.example/a"}, errBadURL},
		{"long genre", Change{Name: "a", URL: "http://radio.example/a", Genre: strings.Repeat("x", maxName+1)}, errBadGenre},
		{"bad country", Change{Name: "a", URL: "http://radio.example/a", Country: "USA"}, errBadCountry},
		{"bad logo", Change{Name: "a", URL: "http://radio.example/a", Logo: "file:///logo.png"}, errBadDetails},
	}

	for _, tt := range tests {
		_, err = NewLibrary(db).UpdateStation(ctx, "a", tt.change)
		require.ErrorIs(t, err, tt.want, tt.name)
	}

	_, err = NewLibrary(db).UpdateStation(ctx, "c", Change{Name: "c", URL: "http://radio.example/c"})
	require.ErrorIs(t, err, ErrNoStation)

	kept, err := Find(ctx, db, "a")
	require.NoError(t, err)
	assert.Equal(t, "http://radio.example/a", kept.URL, "a refused change changes nothing")

	require.NoError(t, db.Close())

	_, err = NewLibrary(db).UpdateStation(ctx, "a", Change{Name: "a", URL: "http://radio.example/a"})
	require.Error(t, err)
}

// TestAddListedDetails covers a station added with what the directory lists. Every detail reads
// back trimmed, with the codec in upper case and the UUID in lower case. A report of its stream
// fills only the description, which the directory does not give.
func TestAddListedDetails(t *testing.T) {
	t.Parallel()

	db := openStore(t)
	ctx := t.Context()

	fip, err := NewLibrary(db).AddStation(ctx, "FIP", "https://icecast.radiofrance.fr/fip-hifi.aac", Details{
		Genre: "jazz / eclectic", Country: "fr", Codec: " aac ", Homepage: " https://www.radiofrance.fr/fip ",
		Logo: " https://www.radiofrance.fr/fip.png ", UUID: strings.ToUpper(fipUUID), Kbps: 192, Variable: false,
	})
	require.NoError(t, err)
	assert.Equal(t, "AAC", fip.Codec)
	assert.Equal(t, fipUUID, fip.UUID)
	assert.Equal(t, "https://www.radiofrance.fr/fip", fip.Homepage)

	require.NoError(t, fill(ctx, db, fip.URL, grooveReport))

	found, err := Find(ctx, db, "FIP")
	require.NoError(t, err)
	assert.Equal(t, "jazz / eclectic", found.Genre, "the listed genre stays")
	assert.Equal(t, "AAC", found.Codec, "the listed codec stays")
	assert.Equal(t, 192, found.Kbps)
	assert.False(t, found.Variable)
	assert.Equal(t, "FR", found.Country)
	assert.Equal(t, grooveReport.Description, found.Description, "the stream fills what the directory left out")
	assert.Equal(t, fipUUID, found.UUID)
	assert.Equal(t, "https://www.radiofrance.fr/fip", found.Homepage)
	assert.Equal(t, "https://www.radiofrance.fr/fip.png", found.Logo, "the listed logo stays")
}

// TestVariableWithoutCodec covers a station added without a codec. Whether its bitrate varies is
// unknown until the stream's report fills it. That is unless the station is known to vary, as an
// HLS stream does.
func TestVariableWithoutCodec(t *testing.T) {
	t.Parallel()

	db := openStore(t)
	ctx := t.Context()

	_, err := NewLibrary(db).AddStation(ctx, "plain", "https://radio.example/plain", Details{UUID: fipUUID})
	require.NoError(t, err)

	_, err = NewLibrary(db).AddStation(ctx, "hls", "https://radio.example/live.m3u8", Details{Variable: true})
	require.NoError(t, err)

	lossless := grooveReport
	lossless.Format.Codec, lossless.Variable = "FLAC", true

	require.NoError(t, fill(ctx, db, "https://radio.example/plain", lossless))

	plain, err := Find(ctx, db, "plain")
	require.NoError(t, err)
	assert.Equal(t, "FLAC", plain.Codec)
	assert.True(t, plain.Variable, "the stream says the bitrate varies")

	hls, err := Find(ctx, db, "hls")
	require.NoError(t, err)
	assert.True(t, hls.Variable)
	assert.Empty(t, hls.Codec)
}

// TestDetailRefusals covers the details the database does not take: an overlong codec, a
// bitrate out of range, a homepage or a logo that is not a web address, and an ID that is not a
// UUID.
func TestDetailRefusals(t *testing.T) {
	t.Parallel()

	db := openStore(t)

	tests := map[string]Details{
		"codec":         {Codec: strings.Repeat("x", maxName+1)},
		"negative kbps": {Kbps: -1},
		"huge kbps":     {Kbps: maxKbps + 1},
		"homepage":      {Homepage: "javascript:alert(1)"},
		"long homepage": {Homepage: "https://radio.example/" + strings.Repeat("x", maxURL)},
		"logo":          {Logo: "file:///etc/passwd"},
		"uuid":          {UUID: "56f6bfc1"},
	}

	for name, details := range tests {
		_, err := NewLibrary(db).AddStation(t.Context(), "a", "https://radio.example/a", details)
		require.ErrorIs(t, err, errBadDetails, name)
	}

	all, err := List(t.Context(), db)
	require.NoError(t, err)
	assert.Empty(t, all, "nothing refused is added")
}
