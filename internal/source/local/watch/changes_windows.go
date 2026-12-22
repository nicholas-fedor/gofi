// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package watch

import (
	"encoding/binary"

	"github.com/fsnotify/fsnotify"
	"golang.org/x/sys/windows"
)

// change is one entry of the changes Windows reports.
type change struct {
	// name is the path that changed, relative to the watched folder.
	name string
	// op is what happened to it.
	op fsnotify.Op
}

const (
	// changeHeader is the size of an entry before its name, in bytes. It holds the offset of the
	// next entry, the action, and the length of the name, of 4 bytes each.
	changeHeader = 12
	// unitSize is the size of a UTF-16 unit of the name, in bytes.
	unitSize = 2
)

// parseChanges reads the entries Windows wrote, in order. It stops at an entry that is cut short.
//
// See https://learn.microsoft.com/en-us/windows/win32/api/winnt/ns-winnt-file_notify_information.
//
// Parameters:
//   - data: the entries.
//
// Returns:
//   - []change: the changes.
func parseChanges(data []byte) []change {
	var changes []change

	for len(data) >= changeHeader {
		next := int(binary.LittleEndian.Uint32(data))
		action := binary.LittleEndian.Uint32(data[4:])
		size := int(binary.LittleEndian.Uint32(data[8:]))

		if size > len(data)-changeHeader {
			break
		}

		name := make([]uint16, 0, size/unitSize)

		for i := changeHeader; i+1 < changeHeader+size; i += unitSize {
			name = append(name, binary.LittleEndian.Uint16(data[i:]))
		}

		if op := opOf(action); op != 0 {
			changes = append(changes, change{name: windows.UTF16ToString(name), op: op})
		}

		if next == 0 || next > len(data) {
			break
		}

		data = data[next:]
	}

	return changes
}

// opOf returns what an action does to a path. A renamed path disappears under its old name and
// appears under its new one.
//
// Parameters:
//   - action: the action of an entry.
//
// Returns:
//   - fsnotify.Op: the change, or 0 for an unknown action.
func opOf(action uint32) fsnotify.Op {
	switch action {
	case windows.FILE_ACTION_ADDED, windows.FILE_ACTION_RENAMED_NEW_NAME:
		return fsnotify.Create
	case windows.FILE_ACTION_REMOVED:
		return fsnotify.Remove
	case windows.FILE_ACTION_RENAMED_OLD_NAME:
		return fsnotify.Rename
	case windows.FILE_ACTION_MODIFIED:
		return fsnotify.Write
	default:
		return 0
	}
}
