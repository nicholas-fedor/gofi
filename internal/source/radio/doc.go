// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package radio plays internet radio stations.
//
// It asks stations for ICY metadata and strips the metadata blocks out of the audio. It reports the
// title of what is on air as it changes. A station that streams over HLS plays through
// [hls.Stream], with the titles of its segments.
//
// It also reports what each station says about its stream when it opens, such as its genre and
// bitrate.
package radio
