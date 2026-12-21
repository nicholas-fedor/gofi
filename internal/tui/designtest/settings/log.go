// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package settings

import (
	"slices"
	"time"

	"github.com/rs/zerolog"

	"github.com/nicholas-fedor/gofi/internal/logging"
)

// BoardLog is what the Log board shows of this run, which is gofi starting, a rescan that could not
// read a file, and two YouTube videos that would not play.
type BoardLog struct{}

// Entries returns the board's entries, oldest first.
//
// Returns:
//   - []logging.Entry: the entries.
//   - int: their count.
func (BoardLog) Entries() ([]logging.Entry, int) {
	none := []logging.Field(nil)
	entries := []logging.Entry{
		{
			Time:    time.Date(2026, time.December, 19, 18, 46, 43, 0, time.UTC),
			Message: "starting", Error: "", Level: zerolog.InfoLevel, Fields: none,
		},
		{
			Time:    time.Date(2026, time.December, 19, 18, 46, 52, 0, time.UTC),
			Message: "rescanned the music folders", Error: "", Level: zerolog.InfoLevel,
			Fields: []logging.Field{{Key: "added", Value: "0"}, {Key: "failed", Value: "1"}},
		},
		{
			Time:    time.Date(2026, time.December, 19, 18, 46, 52, 0, time.UTC),
			Message: "could not index a file", Level: zerolog.WarnLevel, Fields: none,
			Error: "read ~/Music/Bush/I Beat Loneliness/05 I Am Here to Save Your Life.flac: decode flac: " +
				"invalid FLAC signature",
		},
		{
			Time:    time.Date(2026, time.December, 19, 18, 48, 20, 0, time.UTC),
			Message: "playback", Level: zerolog.ErrorLevel,
			Fields: []logging.Field{{Key: "source", Value: "youtube:4"}},
			Error: `play "Deftones - Rocket Skates": read input: yt-dlp: ERROR: [download] Got error: ` +
				`Failed to resolve 'rr8---sn-bvvbaxivnuxqjvm-2ims.googlevideo.com' (Name or service not ` +
				`known). Giving up after 10 retries`,
		},
	}

	return slices.Clone(entries), len(entries)
}
