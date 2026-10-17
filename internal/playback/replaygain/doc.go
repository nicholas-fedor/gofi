// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package replaygain applies the ReplayGain settings to playback. It reads the
// audio.replaygain settings, hands them to the playback controller, and hands them on again
// each time the settings change, so a change applies without a restart.
package replaygain
