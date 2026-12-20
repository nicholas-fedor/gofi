// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package sourcelist

import "github.com/nicholas-fedor/gofi/internal/source"

// TakeUnchecked returns the servers whose status no call has told yet, each once for each time
// the registry built it. The caller checks them and reports each outcome, as any other call's.
//
// Returns:
//   - []source.Connection: the servers, in display order, or nil when none is due.
func (f *Follower) TakeUnchecked() []source.Connection {
	var due []source.Connection

	for i := range f.list {
		src := &f.list[i]
		if src.Status != source.StatusUnchecked {
			continue
		}

		build := f.builds[src.Key]
		if handed, ok := f.checked[src.Key]; ok && handed == build {
			continue
		}

		f.checked[src.Key] = build
		due = append(due, *src)
	}

	return due
}
