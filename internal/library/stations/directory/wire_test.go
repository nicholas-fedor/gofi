// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package directory

import (
	"encoding/json"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestFlexInt covers a number arriving as a JSON number, a string, a boolean, or null. It also
// covers a value that is not a whole number, which fails.
func TestFlexInt(t *testing.T) {
	t.Parallel()

	tests := map[string]flexInt{
		`128`: 128, `"128"`: 128, `" 7 "`: 7, `true`: 1, `false`: 0, `null`: 0, `""`: 0, `-3`: -3,
	}

	for raw, want := range tests {
		var got flexInt

		require.NoError(t, json.Unmarshal([]byte(raw), &got), raw)
		assert.Equal(t, want, got, raw)
	}

	for _, raw := range []string{`1.5`, `"lots"`, `[1]`, `"\x"`} {
		var got flexInt

		require.Error(t, json.Unmarshal([]byte(raw), &got), raw)
	}
}

// TestFlexIntRange covers a number past 32 bits. It reads whole on a 64-bit system and fails on a
// 32-bit system.
func TestFlexIntRange(t *testing.T) {
	t.Parallel()

	const large int64 = 1<<32 + 1

	var got flexInt

	err := json.Unmarshal([]byte(strconv.FormatInt(large, 10)), &got)
	if strconv.IntSize == 32 {
		require.ErrorIs(t, err, strconv.ErrRange)

		return
	}

	require.NoError(t, err)
	assert.Equal(t, large, int64(got))
}

// TestWireStation covers turning a station as sent into a station:
//   - its text, made safe to show.
//   - a station without a valid UUID is left out.
//   - a bitrate out of range, read as unknown.
//   - negative counts, read as none.
//   - its tags. It loses blanks and repeats with at most twenty of them kept.
func TestWireStation(t *testing.T) {
	t.Parallel()

	tags := make([]string, 0, 30)
	for i := range 30 {
		tags = append(tags, "tag"+strings.Repeat("x", i))
	}

	body := `[
		{"stationuuid": "960E57C5-0601-11E8-AE97-52543BE04C81", "name": "Groove\u001b[2J  Salad\n",
		 "tags": "Ambient, ambient,,chill\u0007out", "countrycode": "us", "codec": "MP3",
		 "bitrate": 1000000, "votes": -2, "clickcount": "12", "hls": "1", "lastcheckok": true,
		 "language": "english,English"},
		{"stationuuid": "nope", "name": "No UUID"},
		{"stationuuid": "56f6bfc1-0b2c-4c7f-a7b4-1d6b2a0c3e01", "tags": "` + strings.Join(tags, ",") + `"}
	]`

	var wire []wireStation

	require.NoError(t, json.Unmarshal([]byte(body), &wire))

	found := stationsOf(wire)
	require.Len(t, found, 2, "the station without a valid UUID is left out")

	groove := found[0]
	assert.Equal(t, "960e57c5-0601-11e8-ae97-52543be04c81", groove.UUID)
	assert.Equal(t, "Groove [2J Salad", groove.Name, "control characters do not reach the terminal")
	assert.Equal(t, []string{"Ambient", "chill out"}, groove.Tags)
	assert.Equal(t, []string{"english"}, groove.Languages)
	assert.Equal(t, "US", groove.CountryCode)
	assert.Zero(t, groove.Bitrate)
	assert.Zero(t, groove.Votes)
	assert.Equal(t, 12, groove.ClickCount)
	assert.True(t, groove.HLS)
	assert.True(t, groove.LastCheckOK)

	assert.Len(t, found[1].Tags, maxTags)
	assert.Equal(t, tags[:maxTags], found[1].Tags)
}

// TestWireCount covers a country's code in upper case, a language's in lower case, and a tag
// without one.
func TestWireCount(t *testing.T) {
	t.Parallel()

	var wire []wireCount

	require.NoError(t, json.Unmarshal([]byte(`[
		{"name": "France", "iso_3166_1": "fr", "stationcount": "1234"},
		{"name": "french", "iso_639": "FR", "stationcount": 900},
		{"name": "american english", "iso_639": null, "stationcount": 8},
		{"name": "jazz", "stationcount": 5}
	]`), &wire))

	counts := make([]Count, 0, len(wire))
	for i := range wire {
		counts = append(counts, wire[i].count())
	}

	assert.Equal(t, []Count{
		{Name: "France", Code: "FR", Stations: 1234},
		{Name: "french", Code: "fr", Stations: 900},
		{Name: "american english", Code: "", Stations: 8},
		{Name: "jazz", Code: "", Stations: 5},
	}, counts)
}
