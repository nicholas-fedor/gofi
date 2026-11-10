// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package replaygain works out the ReplayGain each track plays at. [Settings] configure it, and
// [Tracks] keeps the gain of each track the playback controller has loaded. The package also
// reads the audio.replaygain settings and hands them to the controller. It hands them on again
// each time the settings change, so a change applies without a restart.
package replaygain
