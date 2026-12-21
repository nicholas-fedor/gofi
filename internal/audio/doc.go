// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package audio holds the vocabulary every part of gofi shares about the audio it plays.
//
// A [Codec] names an encoding, and gofi's one table of audio formats names the codec of a file
// extension, of a label such as a server reports, and of a media type a server sends. A [Format]
// describes an encoding as it plays, and a [Gain] holds a track's ReplayGain data.
//
// A source hands out a [Stream] of encoded audio, and playback gets a live stream's titles through
// its [LiveFeed].
//
// The audio engine and the stream readers share its frame arithmetic. It turns frames at a rate
// into a time and back without wrapping. It turns seconds with a fraction into a time the same way
// on every platform.
//
// It imports nothing of gofi's own, so every package can use it.
package audio
