// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package scanner walks and reads the user's music folders.
//
// A [Scanner] walks the folders and reads each new or changed file's tags, ReplayGain, and length.
// It decodes the file when its header does not give the length. Then it writes the rows the index
// package lists.
package scanner
