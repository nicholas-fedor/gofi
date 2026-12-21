// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package equalizer reads the audio.equalizer settings as the equalizer's curve and passes it to
// the playback controller. It passes it again each time the settings change, which applies a change
// without a restart.
package equalizer
