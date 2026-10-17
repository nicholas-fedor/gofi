// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package control

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"strings"
	"time"

	"github.com/nicholas-fedor/gofi/internal/ipc"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/output"
	"github.com/nicholas-fedor/gofi/internal/ui/format"
)

// Status text.
const (
	// separator joins the parts of a line.
	separator = " · "
	// loadingStatus takes the status's place while the current entry opens.
	loadingStatus = "loading"
)

// showStatus writes what is playing.
//
// Parameters:
//   - ctx: bounds the call.
//   - player: the running gofi.
//   - out: where the text goes.
//
// Returns:
//   - error: the call or write failure.
func showStatus(ctx context.Context, player Player, out io.Writer) error {
	st, err := player.Status(ctx)
	if err != nil {
		return wrap("status", err)
	}

	return writeStatus(out, &st)
}

// showStatusJSON writes the playback state as JSON.
//
// Parameters:
//   - ctx: bounds the call.
//   - player: the running gofi.
//   - out: where the JSON goes.
//
// Returns:
//   - error: the call or write failure.
func showStatusJSON(ctx context.Context, player Player, out io.Writer) error {
	st, err := player.Status(ctx)
	if err != nil {
		return wrap("status", err)
	}

	return writeStatusJSON(out, &st)
}

// writeStatus writes the playback state as two lines: what is playing, then the position,
// volume, repeat and shuffle. While the current entry opens, the status reads loading.
//
// Parameters:
//   - out: where the text goes.
//   - st: the state.
//
// Returns:
//   - error: the write failure.
func writeStatus(out io.Writer, st *ipc.Status) error {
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

	err := output.Line(out, "%s  %s\n%s / %s%svolume %d%%%srepeat %s%sshuffle %s\n",
		status, now,
		format.Clock(msDuration(st.PositionMs)), format.Clock(msDuration(st.DurationMs)), separator,
		int(math.Round(st.Volume*percent)), separator, st.Repeat, separator, shuffle)
	if err != nil {
		return err
	}

	if st.Error != "" {
		return output.Line(out, "error  %s\n", st.Error)
	}

	return nil
}

// writeStatusJSON writes the playback state as one JSON object.
//
// Parameters:
//   - out: where the JSON goes.
//   - st: the state.
//
// Returns:
//   - error: the write failure.
func writeStatusJSON(out io.Writer, st *ipc.Status) error {
	err := json.NewEncoder(out).Encode(st)
	if err != nil {
		return fmt.Errorf("write status: %w", err)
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
