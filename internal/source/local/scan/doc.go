// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package scan builds and refreshes the index of the user's music folders. A [Scanner] walks
// the folders, reads each new or changed file's tags, ReplayGain and length, decoding the file
// when its header does not give the length, and writes the rows the catalog of the local
// package lists. An [Indexer] runs one scan at a time for the TUI, the commands and the watcher,
// with the music folders the settings name, and reports its progress.
package scan
