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
	// codecOGG is Ogg, as the directory names the codec of a FLAC stream in an Ogg container.
	codecOGG = "OGG"
)

// The Radio board's panel and sample, from the 120x36 frame.
const (
	// RadioBoard is the file name of the Radio board's frame.
	RadioBoard = "radio-120x36.txt"
	// RadioStream is the stream of SomaFM Groove Salad, the station the board plays.
	RadioStream = "https://ice.somafm.com/groovesalad-128-mp3"
	// RadioOnAir is what the board's station says is on air.
	RadioOnAir = "Bonobo - Kerala"
	// RadioAge is how long ago the board's stream title changed.
	RadioAge = 42 * time.Second
	// RadioCursor is the station the board highlights, NTS Radio 1.
	RadioCursor = 2
	// RadioEntry is the queue entry ID of the board's station.
	RadioEntry = 7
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
//   - [time.Time]: the evening of 9 October 2026, in UTC.
func Epoch() time.Time {
	return time.Date(2026, time.October, 9, 20, 0, 0, 0, time.UTC)
}

// BoardStations returns the stations the Radio board lists, in its order, as the store keeps
// them.
//
// Groove Salad streams from [RadioStream], and Radio Paradise's bitrate varies.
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
		{"BBC Radio 6 Music", "Alternative", "HLS/AAC", "UK", 320},
	}

	all := make([]stations.Station, 0, len(rows))
	for _, row := range rows {
		all = append(all, stations.Station{
			Added: time.Time{}, Name: row.name, URL: "https://radio.example/" + strings.ReplaceAll(row.name, " ", "-"),
			Genre: row.genre, Codec: row.codec, Country: row.country, Description: "", Homepage: "", UUID: "", ID: 0,
			Kbps: row.kbps, Variable: false,
		})
	}

	all[0].URL = RadioStream
	all[1].Variable = true

	return all
}

// Decoder returns what the Radio board says decodes a stream of a codec.
//
// The board has gofi decode MP3, FLAC and Vorbis itself and ffmpeg decode AAC. HLS needs the
// ffmpeg the board's machine lacks.
//
// Parameters:
//   - codec: the codec, as [BoardStations] labels it.
//
// Returns:
//   - ffmpeg.Support: the decoder.
func Decoder(codec string) ffmpeg.Support {
	switch codec {
	case codecAAC:
		return ffmpeg.SupportFFmpeg
	case "HLS/AAC":
		return ffmpeg.SupportNeedsFFmpeg
	case "":
		return ffmpeg.SupportUnknown
	default:
		return ffmpeg.SupportNative
	}
}

// Playback returns the playback state the Radio panel of the board shows: SomaFM Groove
// Salad streaming with its title on air.
//
// Returns:
//   - playback.State: the state.
func Playback() playback.State {
	return playback.State{
		Err: nil, StreamTitle: RadioOnAir,
		Queue: []queue.Entry{{Item: queue.Item{
			Source: source.RadioKey, Ref: RadioStream, Title: "SomaFM · Groove Salad", Artist: "", Album: "",
			AlbumRef: "", Genre: "", From: catalog.Origin{Source: "", Ref: ""}, Format: audio.Format{},
			Gain: audio.Gain{},
			Year: 0, Disc: 0, Number: 0, TrackCount: 0, Duration: 0,
		}, ID: RadioEntry}},
		Stream: audio.Live{}, Gain: replaygain.Applied{}, Version: 1, QueueVersion: 0, Seeks: 0, Current: RadioEntry,
		Position: 0, Duration: 0, Volume: designtest.BoardVolume, Status: playback.StatusPlaying,
		Repeat: queue.RepeatOff, Shuffle: false, Loading: false, Reconnecting: false,
		Output: output.Device{Backend: "", Format: "", SampleRate: 0},
	}
}

// ScreenPlayback returns the playback state the whole Radio board shows.
//
// The station streams as the last of 18 queue entries, as the board's sidebar counts them. It is
// an hour and twelve minutes in. It carries what its stream says about itself.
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
