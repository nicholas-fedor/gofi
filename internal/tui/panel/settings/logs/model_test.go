// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package logs

import (
	"slices"
	"testing"
	"time"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/logging"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
)

// growing is a log that more entries are written to between reads.
type growing struct {
	// entries are the entries written so far, oldest first.
	entries []logging.Entry
}

// Entries returns the entries written so far and their count.
//
// Returns:
//   - []logging.Entry: a copy of the entries.
//   - int: the count.
func (g *growing) Entries() ([]logging.Entry, int) {
	return slices.Clone(g.entries), len(g.entries)
}

// add writes an entry at a level, named by its message.
//
// Parameters:
//   - level: the level.
//   - message: the message.
func (g *growing) add(level zerolog.Level, message string) {
	g.entries = append(g.entries, logging.Entry{
		Time: time.Date(2026, time.December, 19, 18, 0, len(g.entries), 0, time.UTC), Message: message, Error: "",
		Fields: nil, Level: level,
	})
}

// messages returns the messages of the entries the section lists, in its order.
//
// Parameters:
//   - s: the section.
//
// Returns:
//   - []string: the messages.
func messages(s *State) []string {
	out := make([]string, 0, len(s.shown))
	for _, entry := range s.shown {
		out = append(out, entry.Message)
	}

	return out
}

// opened returns the section over a log with an info, a warning, and an error, read and fitted to a
// panel with room for five entries.
//
// Returns:
//   - *State: the section.
//   - *growing: the log.
func opened() (*State, *growing) {
	log := &growing{entries: nil}
	log.add(zerolog.InfoLevel, "starting")
	log.add(zerolog.WarnLevel, "slow")
	log.add(zerolog.ErrorLevel, "failed")

	s := New(log)
	s.Resize(layout.Rect{Col: 0, Row: 0, Width: 96, Height: 5 + 3 + listTop + detailRows})
	s.Read()

	return s, log
}

// TestRead covers reading the entries newest first, the filters, entries logged since the last read
// going on top while the cursor stays on its entry, and a section without a log, which lists
// nothing.
func TestRead(t *testing.T) {
	t.Parallel()

	s, log := opened()
	assert.Equal(t, []string{"failed", "slow", "starting"}, messages(s))
	assert.True(t, s.Shows())

	s.SetFilter(FilterWarnings)
	assert.Equal(t, []string{"failed", "slow"}, messages(s))

	s.SetFilter(FilterErrors)
	assert.Equal(t, []string{"failed"}, messages(s))

	s.SetFilter(filters)
	assert.Equal(t, FilterErrors, s.filter, "a filter that is none changes nothing")

	s.SetFilter(FilterAll)
	s.list.Cursor = 1

	log.add(zerolog.InfoLevel, "newer")
	s.Read()
	assert.Equal(t, []string{"newer", "failed", "slow", "starting"}, messages(s))
	assert.Equal(t, "slow", s.shown[s.list.Cursor].Message, "the cursor stays on its entry")

	s.Read()
	assert.Equal(t, 2, s.list.Cursor, "a read with nothing new changes nothing")

	none := New(nil)
	none.Read()
	assert.False(t, none.Shows())
}

// TestShowFailure covers putting the cursor on a failure's newest entry. A filter that hides the
// entry gives way to All, and a failure with no entry, or none named, leaves the cursor on the
// newest entry.
func TestShowFailure(t *testing.T) {
	t.Parallel()

	s, log := opened()
	log.entries[1].Error = "refused"
	log.add(zerolog.ErrorLevel, "later")
	log.entries[3].Error = "refused"
	log.add(zerolog.InfoLevel, "newest")
	log.entries[0].Error = "dropped"

	s.SetFilter(FilterErrors)
	s.ShowFailure("refused")
	assert.Equal(t, FilterErrors, s.filter, "the newest entry of the failure is an error")
	assert.Equal(t, "later", s.shown[s.list.Cursor].Message)

	log.entries[3].Error = ""
	log.add(zerolog.InfoLevel, "one more")
	s.ShowFailure("refused")
	assert.Equal(t, FilterAll, s.filter, "the warning shows under All")
	assert.Equal(t, "slow", s.shown[s.list.Cursor].Message)

	s.ShowFailure("unknown")
	assert.Equal(t, 0, s.list.Cursor)

	s.list.Cursor = 2
	s.ShowFailure("")
	assert.Equal(t, 0, s.list.Cursor)
}
