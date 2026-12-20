// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package logging

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/rs/zerolog"
)

// Entry is one entry of the log, as the TUI shows it.
type Entry struct {
	// Time is when gofi logged the entry.
	Time time.Time
	// Message says what happened, such as could not search.
	Message string
	// Error is the failure the entry reports, or "".
	Error string
	// Fields are the entry's other values, such as the source, in the order gofi logged them.
	Fields []Field
	// Level is how serious the entry is.
	Level zerolog.Level
}

// Field is one value of a log entry, such as its source.
type Field struct {
	// Key names the value, such as source.
	Key string
	// Value is the value as text.
	Value string
}

// Reader reads the entries a log keeps of this run.
type Reader interface {
	// Entries returns the entries kept, oldest first, and how many entries were written so far.
	Entries() ([]Entry, int)
}

// Recent keeps the last entries of this run's log, from info up, for the TUI to show. It takes the
// entries as the log writes them, beside the file.
//
// A Recent is safe for concurrent use.
type Recent struct {
	// entries are the entries kept, oldest first.
	entries []Entry
	// written counts the entries written. A reader compares it to tell when the entries changed.
	written int
	// mu guards entries and written.
	mu sync.Mutex
}

// recentEntries is how many entries a [Recent] keeps.
const recentEntries = 500

// The keys of a log entry's own values, which zerolog writes.
const (
	// keyLevel is the entry's level.
	keyLevel = "level"
	// keyTime is when the entry was written.
	keyTime = "time"
	// keyMessage is the entry's message.
	keyMessage = "message"
	// keyError is the entry's failure.
	keyError = "error"
)

// The recent entries take each entry as the log writes it, with its level, and hand them to the
// TUI.
var (
	_ zerolog.LevelWriter = (*Recent)(nil)
	_ Reader              = (*Recent)(nil)
)

// NewRecent returns an empty keeper of the recent entries.
//
// Returns:
//   - *Recent: the keeper.
func NewRecent() *Recent {
	return &Recent{entries: make([]Entry, 0, recentEntries), written: 0, mu: sync.Mutex{}}
}

// Entries returns the entries kept, oldest first, and how many entries were written so far.
//
// Returns:
//   - []Entry: a copy of the entries.
//   - int: how many entries were written.
func (r *Recent) Entries() ([]Entry, int) {
	r.mu.Lock()
	defer r.mu.Unlock()

	return slices.Clone(r.entries), r.written
}

// Write keeps an entry whose level it reads from the entry itself.
//
// Parameters:
//   - line: the entry, as zerolog writes it.
//
// Returns:
//   - int: len(line).
//   - error: always nil, so the log file is never held up.
func (r *Recent) Write(line []byte) (int, error) {
	entry, ok := parseEntry(line)
	if ok {
		r.keep(&entry)
	}

	return len(line), nil
}

// WriteLevel keeps an entry at info or above and leaves out the rest.
//
// Parameters:
//   - level: the entry's level.
//   - line: the entry, as zerolog writes it.
//
// Returns:
//   - int: len(line).
//   - error: always nil, so the log file is never held up.
func (r *Recent) WriteLevel(level zerolog.Level, line []byte) (int, error) {
	if level < zerolog.InfoLevel || level == zerolog.NoLevel {
		return len(line), nil
	}

	return r.Write(line)
}

// keep adds an entry at info or above, dropping the oldest once 500 are kept.
//
// Parameters:
//   - entry: the entry.
func (r *Recent) keep(entry *Entry) {
	if entry.Level < zerolog.InfoLevel || entry.Level == zerolog.NoLevel {
		return
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	if len(r.entries) == recentEntries {
		r.entries = slices.Delete(r.entries, 0, 1)
	}

	r.entries = append(r.entries, *entry)
	r.written++
}

// parseEntry reads a log entry from a line of zerolog's JSON. The entry's values stay in the order
// zerolog wrote them.
//
// Parameters:
//   - line: the entry.
//
// Returns:
//   - Entry: the entry.
//   - bool: false for a line that is no JSON object.
func parseEntry(line []byte) (Entry, bool) {
	entry := Entry{Time: time.Time{}, Message: "", Error: "", Fields: nil, Level: zerolog.NoLevel}

	dec := json.NewDecoder(bytes.NewReader(line))
	dec.UseNumber()

	start, err := dec.Token()
	if err != nil || start != json.Delim('{') {
		return entry, false
	}

	for dec.More() {
		key, keyErr := dec.Token()

		var value any

		valueErr := dec.Decode(&value)
		if keyErr != nil || valueErr != nil {
			return entry, false
		}

		name, isName := key.(string)
		if !isName {
			return entry, false
		}

		entry.set(name, text(value))
	}

	return entry, true
}

// set puts one value of an entry in its place.
//
// Parameters:
//   - key: the value's key.
//   - value: the value as text.
func (e *Entry) set(key, value string) {
	switch key {
	case keyLevel:
		level, err := zerolog.ParseLevel(value)
		if err == nil {
			e.Level = level
		}
	case keyTime:
		at, err := time.Parse(time.RFC3339, value)
		if err == nil {
			e.Time = at
		}
	case keyMessage:
		e.Message = value
	case keyError:
		e.Error = value
	default:
		e.Fields = append(e.Fields, Field{Key: key, Value: value})
	}
}

// text writes a decoded JSON value as text: a string as it is, and anything else as JSON.
//
// Parameters:
//   - value: the value.
//
// Returns:
//   - string: the text.
func text(value any) string {
	switch value := value.(type) {
	case string:
		return value
	case json.Number:
		return value.String()
	case bool:
		return strconv.FormatBool(value)
	case nil:
		return ""
	default:
		raw, err := json.Marshal(value)
		if err != nil {
			return fmt.Sprint(value)
		}

		return string(raw)
	}
}
