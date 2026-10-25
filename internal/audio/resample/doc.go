// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package resample converts a stream of stereo frames from one sample rate to another through a
// band-limited filter, so nothing above the lower rate's Nyquist frequency folds back into the
// audible band.
package resample
