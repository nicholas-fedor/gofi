// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package store

import (
	"database/sql"
	"time"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/catalog"
)

// TrackScan reads the [TrackColumns] of a row into a track, beside the row's other columns.
type TrackScan struct {
	// track is where the columns go.
	track *catalog.Track
	// ref is the ref column, which keeps any bytes.
	ref []byte
	// gain holds the four nullable ReplayGain columns.
	gain [4]sql.NullFloat64
	// durationMS is the duration column, in milliseconds.
	durationMS int64
}

// TrackColumns lists the columns of the track snapshot that the queue and the playlist entries
// keep, in the order [TrackArgs] gives their values and [TrackScan] reads them.
const TrackColumns = `source, ref, title, artist, artist_ref, album, album_ref, year, duration_ms, codec,
	bit_depth, sample_rate, bitrate, disc, track_number, track_gain, track_peak, album_gain, album_peak`

// TrackValues is the placeholder list of the [TrackColumns] in an INSERT, one per column.
const TrackValues = `?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?`

// TrackArgs returns the values of the [TrackColumns] for a track.
//
// Parameters:
//   - track: the track.
//
// Returns:
//   - []any: the values, in column order.
func TrackArgs(track *catalog.Track) []any {
	gain := &track.Gain

	return []any{
		track.Source, []byte(track.Ref), track.Title, track.Artist, track.ArtistRef, track.Album, track.AlbumRef,
		track.Year,
		track.Duration.Milliseconds(), track.Format.Codec, track.Format.BitDepth, track.Format.SampleRate,
		track.Format.Bitrate, track.Disc, track.Number,
		sql.NullFloat64{Float64: gain.TrackGain, Valid: gain.TrackGainKnown},
		sql.NullFloat64{Float64: gain.TrackPeak, Valid: gain.TrackPeakKnown},
		sql.NullFloat64{Float64: gain.AlbumGain, Valid: gain.AlbumGainKnown},
		sql.NullFloat64{Float64: gain.AlbumPeak, Valid: gain.AlbumPeakKnown},
	}
}

// ScanTrack returns a scan of the [TrackColumns] into track. Put [TrackScan.Dest] among the
// destinations of the row's Scan, then call [TrackScan.Finish].
//
// Parameters:
//   - track: where the columns go.
//
// Returns:
//   - *TrackScan: the scan.
func ScanTrack(track *catalog.Track) *TrackScan {
	return &TrackScan{track: track, ref: nil, gain: [4]sql.NullFloat64{}, durationMS: 0}
}

// GainOf returns the ReplayGain data of the four nullable gain columns a track row keeps, as
// [audio.NewGain] checks them.
//
// Parameters:
//   - columns: the track gain, track peak, album gain and album peak columns.
//
// Returns:
//   - audio.Gain: the gain data, with a NULL column not given.
func GainOf(columns [4]sql.NullFloat64) audio.Gain {
	value := func(column sql.NullFloat64) *float64 {
		if !column.Valid {
			return nil
		}

		return &column.Float64
	}

	return audio.NewGain(value(columns[0]), value(columns[1]), value(columns[2]), value(columns[3]))
}

// Dest returns the scan destinations of the [TrackColumns], in column order.
//
// Returns:
//   - []any: the destinations.
func (s *TrackScan) Dest() []any {
	track := s.track

	return []any{
		&track.Source, &s.ref, &track.Title, &track.Artist, &track.ArtistRef, &track.Album, &track.AlbumRef,
		&track.Year,
		&s.durationMS, &track.Format.Codec, &track.Format.BitDepth, &track.Format.SampleRate,
		&track.Format.Bitrate, &track.Disc, &track.Number, &s.gain[0], &s.gain[1], &s.gain[2], &s.gain[3],
	}
}

// Finish fills in the columns that need converting once the row is scanned: the ref, the
// duration and the ReplayGain data.
func (s *TrackScan) Finish() {
	s.track.Ref = string(s.ref)
	s.track.Duration = time.Duration(s.durationMS) * time.Millisecond
	s.track.Gain = GainOf(s.gain)
}
