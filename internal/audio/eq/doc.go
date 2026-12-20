// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package eq is the 10-band graphic equalizer. A [Curve] sets the gain of each band and a preamp,
// and a [Filter] applies a curve to stereo frames at their sample rate, on the audio thread.
package eq
