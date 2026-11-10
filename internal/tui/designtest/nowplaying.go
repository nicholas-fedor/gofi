// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package designtest

import (
	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/audio/output"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/replaygain"
	"github.com/nicholas-fedor/gofi/internal/scrobble"
)

// The track the Now playing board shows. It is Dissolved Girl, track 6 of the 11 on Mezzanine. It
// is a 16-bit FLAC at 44.1 kHz and 1,011 kbps. It plays at its album gain of −7.1 dB with a peak
// of 0.98.
const (
	// nowPlayingCodec is the track's codec.
	nowPlayingCodec = "FLAC"
	// nowPlayingBits is the track's bit depth.
	nowPlayingBits = 16
	// nowPlayingRate is the track's sample rate, and the audio output's.
	nowPlayingRate = 44100
	// nowPlayingKbps is the track's bitrate.
	nowPlayingKbps = 1011
	// nowPlayingNumber is the track's number on the album.
	nowPlayingNumber = 6
	// nowPlayingCount is how many tracks the album holds.
	nowPlayingCount = 11
	// nowPlayingGain is the album gain the track plays at.
	nowPlayingGain = -7.1
	// nowPlayingPeak is the album's peak.
	nowPlayingPeak = 0.98
)

// NowPlayingOutput is the audio output of the Now playing board: ALSA's default device at
// 44.1 kHz, sent float32 samples.
var NowPlayingOutput = output.Device{Backend: "ALSA default", Format: "float32", SampleRate: nowPlayingRate}

// NowPlayingState returns the playback state of the Now playing board. It is the server state
// playing Dissolved Girl, track 6 of the 11 on Mezzanine. The track is a 16-bit FLAC at 44.1 kHz
// and 1,011 kbps. It plays at its album gain of −7.1 dB with a peak of 0.98.
//
// Returns:
//   - playback.State: the state.
func NowPlayingState() playback.State {
	st := ServerState()
	item := &st.Queue[st.Index()].Item

	item.Format = audio.Format{
		Codec: nowPlayingCodec, BitDepth: nowPlayingBits, SampleRate: nowPlayingRate, Bitrate: nowPlayingKbps,
	}
	item.Number, item.TrackCount = nowPlayingNumber, nowPlayingCount
	st.Gain = replaygain.Applied{
		DB: nowPlayingGain, Peak: nowPlayingPeak, Source: replaygain.SourceAlbum, Limited: false,
	}

	return st
}

// ScrobbleReport returns a report of the play on now in st, with both services linked and on.
// ListenBrainz comes first, as the scrobbler lists them.
//
// Parameters:
//   - st: the playback state, which names the play on now.
//   - listenBrainz: how the play stands with ListenBrainz.
//   - lastfm: how the play stands with Last.fm.
//
// Returns:
//   - *scrobble.Report: the report.
func ScrobbleReport(st *playback.State, listenBrainz, lastfm scrobble.PlayState) *scrobble.Report {
	return &scrobble.Report{Stream: st.StreamTitle, Entry: st.Current, Services: []scrobble.ServiceReport{
		{
			Service: scrobble.ListenBrainz, Queued: 0, Play: listenBrainz, Linked: true, On: true, Failing: false,
			Refused: false,
		},
		{Service: scrobble.Lastfm, Queued: 0, Play: lastfm, Linked: true, On: true, Failing: false, Refused: false},
	}}
}

// Scrobbled returns the Now playing board's report: the play on now in st sent to both services.
//
// Parameters:
//   - st: the playback state, which names the play on now.
//
// Returns:
//   - *scrobble.Report: the report.
func Scrobbled(st *playback.State) *scrobble.Report {
	return ScrobbleReport(st, scrobble.PlaySent, scrobble.PlaySent)
}
