// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package watch

import (
	"encoding/binary"
	"testing"
	"unicode/utf16"

	"github.com/fsnotify/fsnotify"
	"github.com/stretchr/testify/assert"
	"golang.org/x/sys/windows"
)

// entry returns one entry of the changes as Windows writes it, padded to 4 bytes.
//
// Parameters:
//   - action: the action.
//   - name: the path that changed.
//   - last: whether no entry follows.
//
// Returns:
//   - []byte: the entry.
func entry(action uint32, name string, last bool) []byte {
	units := utf16.Encode([]rune(name))

	data := make([]byte, changeHeader, changeHeader+2*len(units)+2)
	binary.LittleEndian.PutUint32(data[4:], action)
	binary.LittleEndian.PutUint32(data[8:], uint32(2*len(units)))

	for _, unit := range units {
		data = binary.LittleEndian.AppendUint16(data, unit)
	}

	for len(data)%4 != 0 {
		data = append(data, 0)
	}

	if !last {
		binary.LittleEndian.PutUint32(data, uint32(len(data)))
	}

	return data
}

// TestParseChanges covers the entries Windows writes, with names outside ASCII, an unknown action,
// and an entry that is cut short.
func TestParseChanges(t *testing.T) {
	t.Parallel()

	data := entry(windows.FILE_ACTION_RENAMED_OLD_NAME, `Björk\Début`, false)
	data = append(data, entry(windows.FILE_ACTION_RENAMED_NEW_NAME, "🎵", false)...)
	data = append(data, entry(99, "unknown", false)...)
	data = append(data, entry(windows.FILE_ACTION_MODIFIED, "a.flac", true)...)

	assert.Equal(t, []change{
		{name: `Björk\Début`, op: fsnotify.Rename}, {name: "🎵", op: fsnotify.Create}, {name: "a.flac", op: fsnotify.Write},
	}, parseChanges(data))

	assert.Empty(t, parseChanges(nil))
	assert.Empty(t, parseChanges(entry(windows.FILE_ACTION_ADDED, "a.flac", true)[:16]))
}
