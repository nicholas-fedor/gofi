// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package remotecli

import (
	"encoding/json"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/nicholas-fedor/gofi/internal/ipc"
	"github.com/nicholas-fedor/gofi/internal/sources/radio"
)

// Output text.
const (
	// separator joins the parts of a line.
	separator = " · "
	// currentMarker marks the entry being heard in the queue list.
	currentMarker = "▶"
	// liveLength takes a live entry's length's place in the queue list, since a radio station
	// has no length.
	liveLength = "live"
	// loadingStatus takes the status's place while the current entry opens.
	loadingStatus = "loading"
)

// WriteStatus writes the playback state as two lines: what is playing, then the position,
// volume, repeat and shuffle. While the current entry opens, the status reads loading.
//
// Parameters:
//   - out: where the text goes.
//   - st: the state.
//
// Returns:
//   - error: the write failure.
func WriteStatus(out io.Writer, st *ipc.Status) error {
	now := "nothing queued"
	if entry, ok := current(st); ok {
		now = describe(&entry)

		// A radio station shows what is on air before the station's name.
		if st.StreamTitle != "" {
			now = st.StreamTitle + separator + entry.Title
		}
	}

	shuffle := "off"
	if st.Shuffle {
		shuffle = "on"
	}

	status := st.Status
	if st.Loading {
		status = loadingStatus
	}

	_, err := fmt.Fprintf(out, "%s  %s\n%s / %s%svolume %d%%%srepeat %s%sshuffle %s\n",
		status, now,
		clock(st.PositionMs), clock(st.DurationMs), separator,
		int(math.Round(st.Volume*percent)), separator, st.Repeat, separator, shuffle)
	if err != nil {
		return fmt.Errorf("write status: %w", err)
	}

	if st.Error != "" {
		_, err = fmt.Fprintf(out, "error  %s\n", st.Error)
		if err != nil {
			return fmt.Errorf("write status: %w", err)
		}
	}

	return nil
}

// WriteStatusJSON writes the playback state as one JSON object.
//
// Parameters:
//   - out: where the JSON goes.
//   - st: the state.
//
// Returns:
//   - error: the write failure.
func WriteStatusJSON(out io.Writer, st *ipc.Status) error {
	err := json.NewEncoder(out).Encode(st)
	if err != nil {
		return fmt.Errorf("write status: %w", err)
	}

	return nil
}

// WriteQueue writes one line per queue entry: a marker on the current one, its ID, what it
// is and its length, or live for a radio station.
//
// Parameters:
//   - out: where the text goes.
//   - st: the state whose queue is listed.
//
// Returns:
//   - error: the write failure.
func WriteQueue(out io.Writer, st *ipc.Status) error {
	if len(st.Queue) == 0 {
		_, err := fmt.Fprintln(out, "the queue is empty")
		if err != nil {
			return fmt.Errorf("write queue: %w", err)
		}

		return nil
	}

	width := len(strconv.FormatUint(st.Queue[len(st.Queue)-1].ID, 10))

	for i := range st.Queue {
		entry := &st.Queue[i]

		marker := " "
		if entry.ID == st.Current {
			marker = currentMarker
		}

		length := clock(entry.DurationMs)
		if entry.Source == radio.Name {
			length = liveLength
		}

		_, err := fmt.Fprintf(out, "%s %*d  %s  %s\n", marker, width, entry.ID, describe(entry), length)
		if err != nil {
			return fmt.Errorf("write queue: %w", err)
		}
	}

	return nil
}

// current returns the entry being heard.
//
// Parameters:
//   - st: the state.
//
// Returns:
//   - ipc.Entry: the entry.
//   - bool: whether an entry is current.
func current(st *ipc.Status) (ipc.Entry, bool) {
	for _, entry := range st.Queue {
		if entry.ID == st.Current {
			return entry, true
		}
	}

	return ipc.Entry{}, false
}

// describe names an entry by its title, artist and album, leaving out what is unknown.
//
// Parameters:
//   - entry: the entry.
//
// Returns:
//   - string: the description.
func describe(entry *ipc.Entry) string {
	parts := []string{entry.Title}

	for _, part := range []string{entry.Artist, entry.Album} {
		if part != "" {
			parts = append(parts, part)
		}
	}

	return strings.Join(parts, separator)
}

// msDuration converts milliseconds to a duration.
//
// Parameters:
//   - ms: the time in milliseconds.
//
// Returns:
//   - [time.Duration]: the duration.
func msDuration(ms int64) time.Duration {
	return time.Duration(ms) * time.Millisecond
}

// clock formats milliseconds as m:ss, or h:mm:ss from an hour up.
//
// Parameters:
//   - ms: the time in milliseconds.
//
// Returns:
//   - string: the formatted time.
func clock(ms int64) string {
	total := msDuration(ms)
	hours, minutes, seconds := int(total.Hours()), int(total.Minutes())%clockBase, int(total.Seconds())%clockBase

	if hours > 0 {
		return fmt.Sprintf("%d:%02d:%02d", hours, minutes, seconds)
	}

	return fmt.Sprintf("%d:%02d", minutes, seconds)
}
