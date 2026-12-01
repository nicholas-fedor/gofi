// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package store

import (
	"database/sql"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/catalog"
)

// TestTrackValues covers the INSERT placeholders matching the track columns one for one.
func TestTrackValues(t *testing.T) {
	t.Parallel()

	assert.Equal(t, strings.Count(TrackColumns, ",")+1, strings.Count(TrackValues, "?"))
	assert.Len(t, TrackArgs(&catalog.Track{}), strings.Count(TrackValues, "?"))
}

// TestTrackRoundTrip covers a track written with its values and read back through a scan beside
// other columns. Every field it keeps comes back, a ref of any bytes among them. Its ReplayGain
// data comes back given or not given as written.
func TestTrackRoundTrip(t *testing.T) {
	t.Parallel()

	db := openTemp(t)
	ctx := t.Context()
	tagged := audio.NewGain(new(-7.0), new(0.5), nil, new(0.8))
	tracks := []catalog.Track{
		{
			Source: "subsonic:3", Ref: "tr-\x00\xff", Title: "Teardrop", Artist: "Massive Attack", ArtistRef: "ar-2",
			Album: "Mezzanine", AlbumRef: "al-7", Year: 1998, Disc: 2, Number: 4,
			Duration: 5*time.Minute + 29*time.Second, Gain: tagged,
			Format: audio.Format{Codec: "FLAC", BitDepth: 24, SampleRate: 96000, Bitrate: 2304},
		},
		{Source: "local", Ref: "/music/a.mp3", Title: "Angel"},
	}

	require.NoError(t, db.Write(ctx, func(tx *sql.Tx) error {
		for i := range tracks {
			args := append(append([]any{i + 1, i}, TrackArgs(&tracks[i])...), 0, "", "")

			_, err := tx.ExecContext(ctx, `INSERT INTO queue (seq, play_pos, `+TrackColumns+`,
				track_count, from_source, from_ref) VALUES (?, ?, `+TrackValues+`, ?, ?, ?)`, args...)
			if err != nil {
				return err
			}
		}

		return nil
	}))

	got, err := Rows(ctx, db.Read(), func(rows *sql.Rows) (catalog.Track, error) {
		var (
			track catalog.Track
			pos   int
		)

		scan := ScanTrack(&track)

		err := rows.Scan(append([]any{&pos}, scan.Dest()...)...)
		scan.Finish()

		return track, err
	}, `SELECT play_pos, `+TrackColumns+` FROM queue ORDER BY seq`)
	require.NoError(t, err)
	assert.Equal(t, tracks, got)
}

// TestGainOf covers the four gain columns becoming ReplayGain data. A NULL column is not given, and
// neither is a value audio.NewGain refuses.
func TestGainOf(t *testing.T) {
	t.Parallel()

	columns := [4]sql.NullFloat64{
		{Float64: -7, Valid: true}, {Float64: 0, Valid: false}, {Float64: 99, Valid: true}, {Float64: 0.8, Valid: true},
	}

	assert.Equal(t, audio.NewGain(new(-7.0), nil, nil, new(0.8)), GainOf(columns))
	assert.Equal(t, audio.Gain{}, GainOf([4]sql.NullFloat64{}))
}
