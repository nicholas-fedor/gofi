// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package scan builds and refreshes the index of the user's music folders.
//
// An [Indexer] runs one scan at a time for the TUI, the commands, and the watcher, with the music
// folders the settings name, and reports its progress. Its scanner package walks the folders and
// writes the rows.
package scan
