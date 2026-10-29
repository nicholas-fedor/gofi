// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package nowplaying

import "github.com/nicholas-fedor/gofi/internal/audio/output"

// State is the state of the Now playing view, which shows the current track large in the main
// panel's place.
type State struct {
	// Output is what the audio output plays through, which the view's Output row names. It is
	// the zero device when it is not known.
	Output output.Device
	// Open reports whether the view shows in place of the open tab.
	Open bool
}
