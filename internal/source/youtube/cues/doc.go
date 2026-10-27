// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package cues reads where a WebM or fragmented MP4 file can be started partway through, from
// the file's first bytes: the header a decoder needs, and the points a decoder can start at, from
// a WebM file's Cues or an MP4 file's sidx box. These are the containers of YouTube's audio
// formats.
package cues
