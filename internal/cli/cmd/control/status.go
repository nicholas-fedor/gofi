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

	"github.com/nicholas-fedor/gofi/internal/cli/output"
	"github.com/nicholas-fedor/gofi/internal/format"
	"github.com/nicholas-fedor/gofi/internal/ipc"
	"github.com/nicholas-fedor/gofi/internal/playback/remote"
)

// Status text.
const (
	// separator joins the parts of a line.
	separator = " · "
	// loadingStatus takes the status's place while the current entry opens.
	loadingStatus = "loading"
	// offlineStatus is the status a JSON follow writes while gofi is not running.
	offlineStatus = "offline"
	// mutedWord follows the volume while the output is muted.
	mutedWord = "muted"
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

	return writeStatus(out, &st, time.Now())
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

// followJSON writes the playback state as one JSON line now and after every change, and an object
// with status offline while gofi is not running. It keeps going across restarts until ctx is
// canceled, which suits status bars.
//
// Parameters:
//   - ctx: cancellation for the follow.
//   - dataDir: the data directory override, or "" for the default.
//   - retry: how long to wait before reconnecting.
//   - out: where the JSON goes.
//
// Returns:
//   - error: nil when ctx was canceled, or the failure that ended the follow.
func followJSON(ctx context.Context, dataDir string, retry time.Duration, out io.Writer) error {
	offline := remote.Status{
		Status: offlineStatus, Repeat: "", Error: "", StreamTitle: "", StreamArt: "", Entry: nil, Version: 0,
		QueueVersion: 0, Current: 0, PositionMs: 0, DurationMs: 0, QueueLength: 0, Volume: 0, Shuffle: false,
		Muted: false, Loading: false, Sleep: nil,
	}

	return remote.Follow(ctx, dataDir, retry, //nolint:wrapcheck // The write and connect failures say what failed.
		func(st *remote.Status) error { return writeStatusJSON(out, st) },
		func() error { return writeStatusJSON(out, &offline) })
}

// followText writes what is playing now and after every change, and a line saying so while
// gofi is not running. It keeps going across restarts until ctx is canceled.
//
// Parameters:
//   - ctx: cancellation for the follow.
//   - dataDir: the data directory override, or "" for the default.
//   - retry: how long to wait before reconnecting.
//   - out: where the text goes.
//
// Returns:
//   - error: nil when ctx was canceled, or the failure that ended the follow.
func followText(ctx context.Context, dataDir string, retry time.Duration, out io.Writer) error {
	return remote.Follow(ctx, dataDir, retry, //nolint:wrapcheck // The write and connect failures say what failed.
		func(st *remote.Status) error { return writeStatus(out, st, time.Now()) },
		func() error { return output.Line(out, "%v\n", ipc.ErrNotRunning) })
}

// writeStatus writes the playback state as two lines. The first says what is playing. The second
// gives the position, volume, repeat, and shuffle, and the sleep timer while it is set. While the
// current entry opens, the status reads loading.
//
// Parameters:
//   - out: where the text goes.
//   - st: the state.
//   - now: the time the sleep timer counts from.
//
// Returns:
//   - error: the write failure.
func writeStatus(out io.Writer, st *remote.Status, now time.Time) error {
	playing := "nothing queued"
	if entry, ok := current(st); ok {
		playing = describe(&entry)

		// A radio station shows what is on air before the station's name.
		if st.StreamTitle != "" {
			playing = st.StreamTitle + separator + entry.Title
		}
	}

	shuffle := "off"
	if st.Shuffle {
		shuffle = "on"
	}

	volume := fmt.Sprintf("%d%%", int(math.Round(st.Volume*percent)))
	if st.Muted {
		volume += " " + mutedWord
	}

	status := st.Status
	if st.Loading {
		status = loadingStatus
	}

	slept := ""
	if st.Sleep != nil {
		slept = separator + "sleep " + sleepText(st.Sleep.Timer(), now)
	}

	err := output.Line(out, "%s  %s\n%s / %s%svolume %s%srepeat %s%sshuffle %s%s\n",
		status, playing,
		format.Clock(msDuration(st.PositionMs)), format.Clock(msDuration(st.DurationMs)), separator,
		volume, separator, st.Repeat, separator, shuffle, slept)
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
func writeStatusJSON(out io.Writer, st *remote.Status) error {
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
//   - remote.Entry: the entry.
//   - bool: whether an entry is current.
func current(st *remote.Status) (remote.Entry, bool) {
	if st.Entry == nil {
		return remote.Entry{}, false
	}

	return *st.Entry, true
}

// describe names an entry by its title, artist, and album, leaving out what is unknown.
//
// Parameters:
//   - entry: the entry.
//
// Returns:
//   - string: the description.
func describe(entry *remote.Entry) string {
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
