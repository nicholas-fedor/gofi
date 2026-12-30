// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package tags reads the tags of the local files. It reads Vorbis comments in FLAC and Ogg files, ID3 tags,
// and the items of MP4 files.
//
// Every format's tags become fields with the names that Vorbis comments use, and one place turns those into
// [Tags]. The time and memory a file takes stay in proportion to its size, whatever its tags claim.
package tags
