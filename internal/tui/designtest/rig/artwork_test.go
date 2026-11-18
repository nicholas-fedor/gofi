// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package rig

import (
	"testing"
	"testing/synctest"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/settings"
)

// TestFarewell covers what the TUI writes as it quits.
//
// A TUI drawing in kitty graphics uploads the pictures of the player's shuffle and repeat icons,
// and its farewell deletes them once. A TUI drawing in half blocks uploads none and writes nothing.
func TestFarewell(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		kitty := New(t, &Config{Settings: map[string]string{settings.CoverArtKey: "kitty"}})
		kitty.Update(tea.EnvMsg{})
		kitty.Update(uv.PrimaryDeviceAttributesEvent{62})
		kitty.Send(tea.ColorProfileMsg{Profile: colorprofile.TrueColor})
		kitty.Size(120, 36)

		assert.Contains(t, kitty.Farewell(), "a=d")
		assert.Empty(t, kitty.Farewell(), "every image is deleted once")

		blocks := New(t, &Config{Settings: map[string]string{settings.CoverArtKey: "blocks"}})
		blocks.Send(tea.EnvMsg{})
		blocks.Send(tea.ColorProfileMsg{Profile: colorprofile.TrueColor})
		blocks.Size(120, 36)

		assert.Empty(t, blocks.Farewell())
	})
}
