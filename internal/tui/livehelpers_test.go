// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"strings"
	"testing"
	"time"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/radio"
	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// The Radio board's player, from the 120x36 frame.
const (
	// radioScreenQueue is how many entries the board's queue holds, as its sidebar counts them,
	// with the station last.
	radioScreenQueue = 18
	// radioScreenListening is how long the board's station has played.
	radioScreenListening = time.Hour + 12*time.Minute + 4*time.Second
	// radioScreenFirstID is the queue entry ID of the first track before the station.
	radioScreenFirstID = 100
)

// radioScreenStream returns what the board's station says about its stream.
//
// Returns:
//   - audio.Live: SomaFM Groove Salad's MP3 stream at 128 kbps with ICY metadata.
func radioScreenStream() audio.Live {
	return audio.Live{
		Name: "SomaFM: Groove Salad", Genre: "Ambient", Description: "Ambient beats & grooves",
		Format:   audio.Format{Codec: "MP3", BitDepth: 0, SampleRate: 0, Bitrate: 128},
		Variable: false, ICY: true,
	}
}

// radioScreenPlayback returns the playback state the whole Radio board shows. The station streams
// as the last of 18 queue entries, as its sidebar counts them. It is an hour and twelve minutes in
// and carries what its stream says about itself.
//
// Returns:
//   - playback.State: the state.
func radioScreenPlayback() playback.State {
	st := radio.Playback()
	tracks := designtest.State().Queue
	queued := make([]queue.Entry, 0, radioScreenQueue)

	for i := range radioScreenQueue - 1 {
		entry := tracks[i%len(tracks)]
		entry.ID = uint64(radioScreenFirstID + i)
		queued = append(queued, entry)
	}

	st.Queue = append(queued, st.Queue...)
	st.Position = radioScreenListening
	st.Stream = radioScreenStream()

	return st
}

// liveRows renders the Albums view at a size with st and returns its plain rows.
//
// Parameters:
//   - t: the test.
//   - width: the window width.
//   - height: the window height.
//   - st: the playback state.
//
// Returns:
//   - []string: the rows.
func liveRows(t *testing.T, width, height int, st *playback.State) []string {
	t.Helper()

	vw := designView(t, "radio-120x36.txt")
	vw.tab = panelview.TabAlbums

	return strings.Split(render(width, height, st, &vw, designtest.Palette(t)).Plain(), "\n")
}

// withNext returns st with Man Next Door queued after the station.
//
// Parameters:
//   - st: the state.
//
// Returns:
//   - playback.State: the state with one more entry.
func withNext(st playback.State) playback.State {
	st.Queue = append(st.Queue, designtest.State().Queue[1])

	return st
}
