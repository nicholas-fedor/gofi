// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package radio

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
)

// failedEntry is the queue entry of a station that would not play.
const failedEntry = 900

// errUnreachable stands in for a station that does not answer.
var errUnreachable = errors.New("404 Not Found")

// failedPlayback returns a snapshot whose error names a station that failed to open, queued
// after the snapshot's own entries.
//
// Parameters:
//   - st: the snapshot it builds on.
//   - name: the station's name.
//   - stream: the station's stream address.
//
// Returns:
//   - playback.State: the snapshot.
func failedPlayback(st *playback.State, name, stream string) playback.State {
	failed := *st
	entry := playback.Entry{Item: stations.Item(name, stream, "", 0), ID: failedEntry}
	failed.Queue = append(slices.Clone(st.Queue), entry)
	failed.Err = &playback.PlayError{Err: errUnreachable, Op: "open", Title: name, ID: entry.ID}

	return failed
}

// TestFailedStations covers reading the stations out of a snapshot's error: a station alone, a
// track beside it, an entry no longer queued, and no error.
func TestFailedStations(t *testing.T) {
	t.Parallel()

	st := designtest.RadioPlayback()
	station := failedPlayback(&st, "Talk Radio Europe", "https://example.com/tre")

	track := station
	track.Queue = append(slices.Clone(station.Queue), playback.Entry{
		Item: playback.Item{Source: "local", Ref: "a.flac", Title: "Angel"}, ID: failedEntry + 1,
	})
	track.Err = errors.Join(station.Err, &playback.PlayError{
		Err: errUnreachable, Op: "open", Title: "Angel", ID: failedEntry + 1,
	})

	gone := station
	gone.Queue = st.Queue

	for name, tc := range map[string]struct {
		st    *playback.State
		want  []string
		alone bool
	}{
		"station":  {st: &station, want: []string{"https://example.com/tre"}, alone: true},
		"tracks":   {st: &track, want: []string{"https://example.com/tre"}, alone: false},
		"unqueued": {st: &gone, want: []string{}, alone: false},
		"none":     {st: &st, want: []string{}, alone: false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			streams, alone := FailedStations(tc.st)
			assert.Equal(t, tc.want, streams)
			assert.Equal(t, tc.alone, alone)
		})
	}
}

// TestRadioNoteFailures covers the stations the view marks: a station that fails stays marked
// while it opens again and while it redials, and is unmarked once it is heard. The marks it hands
// out are its own copy.
func TestRadioNoteFailures(t *testing.T) {
	t.Parallel()

	st := designtest.RadioPlayback()
	s := boardView(t, &st)

	base := designtest.RadioPlayback()
	failed := failedPlayback(&base, "SomaFM · Groove Salad", designtest.RadioStream)
	s.Observe(&failed)
	assert.Equal(t, map[string]bool{designtest.RadioStream: true}, s.FailedStreams())

	marks := s.FailedStreams()
	clear(marks)
	assert.Len(t, s.FailedStreams(), 1, "the view keeps its own marks")

	for name, change := range map[string]func(*playback.State){
		"opening":   func(again *playback.State) { again.Loading = true },
		"redialing": func(again *playback.State) { again.Reconnecting = true },
		"paused":    func(again *playback.State) { again.Status = playback.StatusPaused },
	} {
		again := designtest.RadioPlayback()
		change(&again)
		s.Observe(&again)
		assert.Len(t, s.FailedStreams(), 1, name)
	}

	s.Observe(&st)
	assert.Empty(t, s.FailedStreams(), "a station heard is no longer marked")
}

// TestDrawRadioFailedStation covers a listed station that would not play: the failed mark in
// the error color, and the rest of its row dimmed.
func TestDrawRadioFailedStation(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	st := designtest.RadioPlayback()
	s := boardView(t, &st)
	station := s.Stations()[1]

	failed := failedPlayback(&st, station.Name, station.URL)
	s.Observe(&failed)
	s.Observe(&st)

	panel := designtest.RadioPanel()
	cv := drawnRadio(t, panel.Width, panel.Height, &st, s)
	plain := strings.Split(cv.Plain(), "\n")
	rows := strings.Split(cv.Render(), "\n")

	assert.True(t, strings.HasPrefix(plain[4], "│"+style.GlyphFailed+" "+station.Name), plain[4])

	dim := designtest.StyleCode(t, pal.Style(theme.TextDim, theme.Background, false))
	assert.Equal(t, designtest.StyleCode(t, pal.Style(theme.Error, theme.Background, false)),
		designtest.StyleAt(t, rows[4], style.GlyphFailed))
	assert.Equal(t, dim, designtest.StyleAt(t, rows[4], station.Name))
	assert.Equal(t, dim, designtest.StyleAt(t, rows[4], station.Genre))
}
