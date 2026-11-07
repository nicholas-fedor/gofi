// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package stationtest serves fake internet radio stations for tests. [Station] streams silent MP3
// audio with ICY headers and metadata. [HLS] streams over HLS, a live playlist of silent MP3
// segments whose ID3 tags name what is on air.
package stationtest
