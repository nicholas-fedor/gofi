// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package radio

import (
	"strings"
	"time"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/audio/ffmpeg"
	"github.com/nicholas-fedor/gofi/internal/audio/output"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/playback/replaygain"
	"github.com/nicholas-fedor/gofi/internal/playback/sleep"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
)

// radioRow is a station as the Radio board lists it.
type radioRow struct {
	// name is the station's name.
	name string
	// genre is its genre.
	genre string
	// codec is its stream's codec, as the store labels it.
	codec string
	// country is its country code.
	country string
	// kbps is its stream's bitrate.
	kbps int
}

// Codecs the Radio and Browse boards list, as the store and the directory label them.
const (
	// codecAAC is AAC.
	codecAAC = "AAC"
	// codecMP3 is MP3.
	codecMP3 = "MP3"
	// codecOGG is Ogg, which is the codec the directory gives for a FLAC stream in an Ogg
	// container.
	codecOGG = "OGG"
)

// The Radio board's panel and sample, from the 120x36 frame.
const (
	// RadioBoard is the file name of the Radio board's frame.
	RadioBoard = "radio-120x36.txt"
	// RadioStream is the stream of SomaFM Groove Salad, the station the board plays.
	RadioStream = "https://ice.somafm.com/groovesalad-128-mp3"
	// ntsStream is the stream of NTS Radio 1.
	ntsStream = "https://stream-relay-geo.ntslive.net/stream"
	// ntsLogo is NTS Radio 1's logo, as the Edit station board shows it.
	ntsLogo = "https://www.nts.live/apple-touch-icon.png"
	// RadioOnAir is what the board's station says is on air.
	RadioOnAir = "Bonobo - Kerala"
	// RadioAge is how long ago the board's stream title changed.
	RadioAge = 42 * time.Second
	// RadioCursor is the row of NTS Radio 1, the station the board highlights, among the board's
	// stations, counted from 0.
	RadioCursor = 4
	// radioEntry is the queue entry ID of the board's station.
	radioEntry = 7
	// radioCol is the frame column of the Radio panel's left border.
	radioCol = 24
	// radioTop is the frame row of the Radio panel's top border.
	radioTop = 1
	// radioWidth is the width of the Radio panel, border included.
	radioWidth = 96
	// radioHeight is the height of the Radio panel, border included.
	radioHeight = 29
)

// The whole Radio board's player, from the 120x36 frame.
const (
	// screenQueue is how many entries the board's queue holds, as its sidebar counts them.
	//
	// The station is last.
	screenQueue = 18
	// screenListening is how long the board's station has played.
	screenListening = time.Hour + 12*time.Minute + 4*time.Second
	// screenFirstID is the queue entry ID of the first track before the station.
	screenFirstID = 100
	// screenKbps is the bitrate the board's station says its stream has.
	screenKbps = 128
)

// Panel returns where the Radio board's panel is in its frame, border included.
//
// Returns:
//   - layout.Rect: the panel.
func Panel() layout.Rect {
	return layout.Rect{Col: radioCol, Row: radioTop, Width: radioWidth, Height: radioHeight}
}

// Epoch returns the time the Radio tests' clocks start at.
//
// Returns:
//   - [time.Time]: the evening of October 9, 2026, in UTC.
func Epoch() time.Time {
	return time.Date(2026, time.October, 9, 20, 0, 0, 0, time.UTC)
}

// BoardStations returns the stations the Radio board lists, as the store keeps them. They are in
// the order the user added them, which the stations library sorts by name.
//
// Groove Salad streams from [RadioStream], and NTS Radio 1 from the stream the Edit station board
// shows, with the logo it shows. Radio Paradise's bitrate varies.
//
// Returns:
//   - []stations.Station: the stations.
func BoardStations() []stations.Station {
	rows := []radioRow{
		{"SomaFM · Groove Salad", "Ambient / downtempo", codecMP3, "US", 128},
		{"Radio Paradise · Main Mix", "Eclectic", "FLAC", "US", 900},
		{"NTS Radio 1", "Eclectic", codecAAC, "UK", 128},
		{"KEXP 90.3", "Indie / alternative", codecAAC, "US", 160},
		{"FIP", "Jazz / eclectic", codecMP3, "FR", 192},
		{"dublab", "Experimental", codecMP3, "US", 128},
		{"WFMU", "Freeform", codecMP3, "US", 128},
		// The store labels codecs in upper case, and the list cases Vorbis as the board does.
		{"SomaFM · Drone Zone", "Ambient", "VORBIS", "US", 128},
		{"BBC Radio 6 Music", "Alternative", codecAAC, "UK", 320},
	}

	all := make([]stations.Station, 0, len(rows))
	for _, row := range rows {
		all = append(all, stations.Station{
			Added: time.Time{}, Name: row.name, URL: "https://radio.example/" + strings.ReplaceAll(row.name, " ", "-"),
			Genre: row.genre, Codec: row.codec, Country: row.country, Description: "", Homepage: "", Logo: "",
			UUID: "", ID: 0, Kbps: row.kbps, Variable: false,
		})
	}

	all[0].URL = RadioStream
	all[1].Variable = true
	all[2].URL, all[2].Logo = ntsStream, ntsLogo

	return all
}

// BoardFFmpeg returns the ffmpeg of the Radio boards' machine, which decodes their AAC stations.
//
// Returns:
//   - *ffmpeg.Decoder: a decoder that only stands for ffmpeg being installed, and runs nothing.
func BoardFFmpeg() *ffmpeg.Decoder {
	return &ffmpeg.Decoder{}
}

// Decoder returns what decodes a stream of a codec on the Radio boards' machine.
//
// gofi decodes MP3, FLAC and Vorbis itself, and ffmpeg decodes AAC.
//
// Parameters:
//   - codec: the codec, as [BoardStations] labels it.
//
// Returns:
//   - ffmpeg.Support: the decoder.
func Decoder(codec string) ffmpeg.Support {
	return ffmpeg.SupportFor(codec, BoardFFmpeg())
}

// Playback returns the playback state the Radio panel of the board shows: SomaFM Groove
// Salad streaming with its title on air.
//
// Returns:
//   - playback.State: the state.
func Playback() playback.State {
	return playback.State{
		Err: nil, StreamTitle: RadioOnAir, StreamArt: "",
		Queue: []queue.Entry{{Item: queue.Item{
			Source: source.RadioKey, Ref: RadioStream, Title: "SomaFM · Groove Salad", Artist: "", ArtistRef: "",
			Album:    "",
			AlbumRef: "", Genre: "", From: catalog.Origin{Source: "", Ref: ""}, Format: audio.Format{},
			Gain: audio.Gain{},
			Year: 0, Disc: 0, Number: 0, TrackCount: 0, Duration: 0,
		}, ID: radioEntry}},
		Stream: audio.Live{}, Gain: replaygain.Applied{}, Version: 1, QueueVersion: 0, Seeks: 0, Current: radioEntry,
		Position: 0, Duration: 0, Volume: designtest.BoardVolume, Status: playback.StatusPlaying,
		Repeat: queue.RepeatOff, Shuffle: false, Muted: false, Loading: false, Reconnecting: false,
		Sleep:  sleep.Timer{At: time.Time{}, TrackEnd: false},
		Output: output.Device{Backend: "", Format: "", SampleRate: 0},
	}
}

// ScreenPlayback returns the playback state the whole Radio board shows.
//
// The station streams as the last of 18 queue entries, as the board's sidebar counts them. It is
// an hour and twelve minutes in. It has what its stream says about itself.
//
// Returns:
//   - playback.State: the state.
func ScreenPlayback() playback.State {
	st := Playback()
	tracks := designtest.State().Queue
	queued := make([]queue.Entry, 0, screenQueue)

	for i := range screenQueue - 1 {
		entry := tracks[i%len(tracks)]

		entry.ID = uint64(screenFirstID + i)
		queued = append(queued, entry)
	}

	st.Queue = append(queued, st.Queue...)
	st.Position = screenListening
	st.Stream = audio.Live{
		Name: "SomaFM: Groove Salad", Genre: "Ambient", Description: "Ambient beats & grooves",
		Format:   audio.Format{Codec: codecMP3, BitDepth: 0, SampleRate: 0, Bitrate: screenKbps},
		Variable: false, ICY: true,
	}

	return st
}
