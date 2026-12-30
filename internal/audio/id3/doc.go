// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package id3 reads ID3 tags, which hold the details of an MP3 file and of packed audio segments.
//
// [Frames] yields the frames of an ID3v2.2, ID3v2.3, or ID3v2.4 tag, and [ParseV1] reads an ID3v1 tag. The
// time and memory a tag takes grow no faster than its size, whatever it holds.
package id3
