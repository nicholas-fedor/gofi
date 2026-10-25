// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package stations

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library/stations/mocks"
	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/radio"
)

// grooveURL is the stream URL of the stations the tests add.
const grooveURL = "https://ice.somafm.com/groovesalad-128-mp3"

// grooveReport is what the Groove Salad stream says about itself.
var grooveReport = playback.Stream{
	Name:        "SomaFM: Groove Salad",
	Genre:       "Ambient Chill",
	Description: "Ambient beats & grooves",
	Format:      media.Format{Codec: "MP3", BitDepth: 0, SampleRate: 0, Bitrate: 128},
	Variable:    false,
	ICY:         true,
}

// TestFillKeepsUserDetails covers a report filling only the details still unknown: the genre
// and country the user gave stay, the codec, bitrate and description come from the stream, a
// second report changes nothing already filled, and every station with the stream URL is
// filled.
func TestFillKeepsUserDetails(t *testing.T) {
	t.Parallel()

	db := openStore(t)
	ctx := t.Context()

	_, err := AddDetailed(ctx, db, "Groove Salad", grooveURL, Details{Genre: "Ambient / downtempo", Country: "us"})
	require.NoError(t, err)

	_, err = Add(ctx, db, "Groove Salad again", grooveURL)
	require.NoError(t, err)

	require.NoError(t, Fill(ctx, db, grooveURL, grooveReport))

	later := grooveReport
	later.Genre, later.Description = "Electronic", "Changed"
	later.Format.Codec, later.Format.Bitrate, later.Variable = "AAC", 64, true
	require.NoError(t, Fill(ctx, db, grooveURL, later))

	user, err := Find(ctx, db, "Groove Salad")
	require.NoError(t, err)
	assert.Equal(t, "Ambient / downtempo", user.Genre, "the user's genre stays")
	assert.Equal(t, "US", user.Country)
	assert.Equal(t, "MP3", user.Codec)
	assert.Equal(t, 128, user.Kbps)
	assert.False(t, user.Variable)
	assert.Equal(t, "Ambient beats & grooves", user.Description, "the first report's description stays")

	plain, err := Find(ctx, db, "Groove Salad again")
	require.NoError(t, err)
	assert.Equal(t, "Ambient Chill", plain.Genre, "an unknown genre comes from the stream")
	assert.Empty(t, plain.Country, "streams do not report a country")
	assert.Equal(t, "MP3", plain.Codec)
}

// TestFillUnknownStaysUnknown covers a report that says nothing leaving every detail unknown,
// so a later report still fills them, with whether the bitrate varies known only once the codec
// is.
func TestFillUnknownStaysUnknown(t *testing.T) {
	t.Parallel()

	db := openStore(t)
	ctx := t.Context()

	_, err := Add(ctx, db, "Paradise", "https://radio.example/flac")
	require.NoError(t, err)

	silent := playback.Stream{
		Name: "", Genre: "", Description: "", Variable: true, ICY: false,
		Format: media.Format{Codec: "", BitDepth: 0, SampleRate: 0, Bitrate: -5},
	}
	require.NoError(t, Fill(ctx, db, "https://radio.example/flac", silent))

	station, err := Find(ctx, db, "Paradise")
	require.NoError(t, err)
	assert.Zero(t, station.Kbps, "a bitrate that is not one stays unknown")
	assert.False(t, station.Variable)

	lossless := silent
	lossless.Format.Codec, lossless.Format.Bitrate = "FLAC", 900
	require.NoError(t, Fill(ctx, db, "https://radio.example/flac", lossless))

	station, err = Find(ctx, db, "Paradise")
	require.NoError(t, err)
	assert.Equal(t, "FLAC", station.Codec)
	assert.Equal(t, 900, station.Kbps)
	assert.True(t, station.Variable, "the earlier report left it unknown, so this one fills it")
}

// TestFillCuts covers overlong reported details being cut to their limits in characters, and a
// failed write.
func TestFillCuts(t *testing.T) {
	t.Parallel()

	db := openStore(t)
	ctx := t.Context()

	_, err := Add(ctx, db, "Long", grooveURL)
	require.NoError(t, err)

	long := grooveReport
	long.Genre, long.Description = strings.Repeat("é", maxName+5), strings.Repeat("ü", maxText+5)
	require.NoError(t, Fill(ctx, db, grooveURL, long))

	station, err := Find(ctx, db, "Long")
	require.NoError(t, err)
	assert.Equal(t, strings.Repeat("é", maxName), station.Genre)
	assert.Equal(t, strings.Repeat("ü", maxText), station.Description)

	require.NoError(t, db.Close())
	require.Error(t, Fill(ctx, db, grooveURL, grooveReport))
}

// TestForwardStreams covers each report reaching the player under the radio source after the
// station's details are filled, so a list read on the snapshot that follows shows them, and the
// forwarding ending with its context.
func TestForwardStreams(t *testing.T) {
	t.Parallel()

	db := openStore(t)
	ctx, cancel := context.WithCancel(t.Context())

	_, err := Add(ctx, db, "Groove Salad", grooveURL)
	require.NoError(t, err)

	streams := radio.NewStreams()
	streams.Set(grooveURL, grooveReport)

	player := mocks.NewMockPlayer(t)
	player.EXPECT().SetStream(mock.Anything, sources.RadioKey, grooveURL, grooveReport).
		RunAndReturn(func(ctx context.Context, _, _ string, _ playback.Stream) error {
			// ForwardStreams calls the player on the test's own goroutine, so require may stop it.
			station, findErr := Find(ctx, db, "Groove Salad")
			require.NoError(t, findErr)
			assert.Equal(t, "MP3", station.Codec, "the details are filled before the player hears")

			cancel()

			return nil
		}).Once()

	log := zerolog.Nop()
	ForwardStreams(ctx, db, streams, player, &log)
}

// TestForwardStreamsFailures covers a failed fill being logged while the player still hears
// the report, and the forwarding ending when the player stops.
func TestForwardStreamsFailures(t *testing.T) {
	t.Parallel()

	db := openStore(t)
	require.NoError(t, db.Close())

	streams := radio.NewStreams()
	streams.Set(grooveURL, grooveReport)

	player := mocks.NewMockPlayer(t)
	player.EXPECT().SetStream(mock.Anything, sources.RadioKey, grooveURL, grooveReport).Return(playback.ErrClosed).Once()

	var logged bytes.Buffer

	log := zerolog.New(&logged)
	ForwardStreams(t.Context(), db, streams, player, &log)

	assert.Contains(t, logged.String(), "could not record what the station's stream reported")
}
