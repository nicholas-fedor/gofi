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
	"github.com/nicholas-fedor/gofi/internal/source"
)

// TestInit covers the command the TUI starts with, over no sources so it counts nothing.
//
// The auto appearance asks the terminal for its background. A forced appearance starts nothing.
func TestInit(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		none := []source.Connection{}
		auto := New(t, &Config{Settings: map[string]string{settings.AppearanceKey: "auto"}, Options: nil, Sources: none})
		assert.NotNil(t, auto.Screen().Init())

		dark := New(t, &Config{Settings: nil, Options: nil, Sources: none})
		assert.Nil(t, dark.Screen().Init())
	})
}

// TestRedraw covers the frame drawn anew matching the frame the TUI shows, with the mouse on and
// off.
func TestRedraw(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		for _, mouse := range []string{"true", "false"} {
			r := New(t, &Config{Settings: map[string]string{settings.MouseKey: mouse}, Options: nil, Sources: nil})
			r.Size(120, 36)

			assert.Equal(t, r.View().Content, r.Screen().Frame().Render(), "ui.mouse %s", mouse)
		}
	})
}

// TestCanvas covers the canvas drawn anew holding the frame the TUI shows, cell for cell.
func TestCanvas(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := New(t, &Config{})
		r.Size(120, 36)

		cv := r.Screen().Frame()

		assert.Equal(t, r.Frame(), cv.Plain())
		assert.Equal(t, r.View().Content, cv.Render())
	})
}

// TestScreen covers the root model the rig hands out being the one the TUI runs, which draws the
// frame the TUI shows.
func TestScreen(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := New(t, &Config{Settings: nil, Options: nil, Sources: nil})
		r.Size(120, 36)

		assert.Equal(t, r.View().Content, r.Screen().View().Content)
	})
}

// TestReattach covers the TUI showing the same frame after a reattach, which forgets only what
// belonged to the terminal before.
func TestReattach(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := New(t, &Config{Settings: nil, Options: nil, Sources: nil})
		r.Size(120, 36)

		before := r.Frame()

		r.Screen().Reattach()
		assert.Equal(t, before, r.Frame())
	})
}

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

		assert.Contains(t, kitty.Screen().Farewell(), "a=d")
		assert.Empty(t, kitty.Screen().Farewell(), "every image is deleted once")

		blocks := New(t, &Config{Settings: map[string]string{settings.CoverArtKey: "blocks"}})
		blocks.Send(tea.EnvMsg{})
		blocks.Send(tea.ColorProfileMsg{Profile: colorprofile.TrueColor})
		blocks.Size(120, 36)

		assert.Empty(t, blocks.Screen().Farewell())
	})
}
