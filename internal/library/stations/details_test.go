// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package stations

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fipUUID is the radio-browser ID of the station the tests add from the directory.
const fipUUID = "56f6bfc1-0b2c-4c7f-a7b4-1d6b2a0c3e01"

// TestAddListedDetails covers a station added with what the directory lists. Every detail reads
// back trimmed, with the codec in upper case and the UUID in lower case. A report of its stream
// fills only the description, which the directory does not give.
func TestAddListedDetails(t *testing.T) {
	t.Parallel()

	db := openStore(t)
	ctx := t.Context()

	fip, err := NewLibrary(db).AddStation(ctx, "FIP", "https://icecast.radiofrance.fr/fip-hifi.aac", Details{
		Genre: "jazz / eclectic", Country: "fr", Codec: " aac ", Homepage: " https://www.radiofrance.fr/fip ",
		UUID: strings.ToUpper(fipUUID), Kbps: 192, Variable: false,
	})
	require.NoError(t, err)
	assert.Equal(t, "AAC", fip.Codec)
	assert.Equal(t, fipUUID, fip.UUID)
	assert.Equal(t, "https://www.radiofrance.fr/fip", fip.Homepage)

	require.NoError(t, Fill(ctx, db, fip.URL, grooveReport))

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
}

// TestVariableWithoutCodec covers whether a bitrate varies staying unknown without a codec, so
// the stream's report fills it. That is unless the station is known to vary, as an HLS stream
// does.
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

	require.NoError(t, Fill(ctx, db, "https://radio.example/plain", lossless))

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
// bitrate out of range, a homepage that is not a web address, and an ID that is not a UUID.
func TestDetailRefusals(t *testing.T) {
	t.Parallel()

	db := openStore(t)

	tests := map[string]Details{
		"codec":         {Codec: strings.Repeat("x", maxName+1)},
		"negative kbps": {Kbps: -1},
		"huge kbps":     {Kbps: maxKbps + 1},
		"homepage":      {Homepage: "javascript:alert(1)"},
		"long homepage": {Homepage: "https://radio.example/" + strings.Repeat("x", maxURL)},
		"uuid":          {UUID: "56f6bfc1"},
	}

	for name, details := range tests {
		_, err := NewLibrary(db).AddStation(t.Context(), "a", "https://radio.example/a", details)
		require.ErrorIs(t, err, ErrBadDetails, name)
	}

	all, err := List(t.Context(), db)
	require.NoError(t, err)
	assert.Empty(t, all, "nothing refused is added")
}
