// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playback

import (
	"github.com/nicholas-fedor/gofi/internal/audio/output"
	"github.com/nicholas-fedor/gofi/internal/tui/components/pane"
)

// State is the Playback section, which shows what the audio output plays through.
//
// It holds no lock, so only the update loop may use it.
type State struct {
	// host is the Settings view, which holds the settings and the open menu.
	host pane.Host
	// output is what the audio output plays through.
	output output.Device
}

// New returns the Playback section.
//
// Parameters:
//   - host: the Settings view, which holds the settings and the open menu.
//   - device: what the audio output plays through as the view opens.
//
// Returns:
//   - *State: the section.
func New(host pane.Host, device output.Device) *State {
	return &State{host: host, output: device}
}

// SetOutput takes what the audio output plays through now, once the output reports its rate.
//
// The Output row names it, such as the rate an output that follows the tracks' rates switched to.
//
// Parameters:
//   - device: the output.
func (s *State) SetOutput(device output.Device) {
	if device.SampleRate > 0 {
		s.output = device
	}
}
