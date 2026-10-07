// Copyright (c) 2026 - Nicholas Fedor <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"errors"
	"fmt"
	"image/color"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
)

var errRefused = errors.New("refused")

// fakeControls records controller calls as strings.
type fakeControls struct {
	err   error
	calls []string
}

func (f *fakeControls) record(call string) error {
	f.calls = append(f.calls, call)

	return f.err
}

func (f *fakeControls) Toggle(context.Context) error { return f.record("toggle") }
func (f *fakeControls) Next(context.Context) error   { return f.record("next") }
func (f *fakeControls) Prev(context.Context) error   { return f.record("prev") }

func (f *fakeControls) Seek(_ context.Context, pos time.Duration) error {
	return f.record("seek " + pos.String())
}

func (f *fakeControls) SetVolume(_ context.Context, volume float64) error {
	return f.record(fmt.Sprintf("volume %.2f", volume))
}

func (f *fakeControls) SetRepeat(_ context.Context, mode playback.Repeat) error {
	return f.record("repeat " + mode.String())
}

func (f *fakeControls) SetShuffle(_ context.Context, on bool) error {
	return f.record(fmt.Sprintf("shuffle %t", on))
}

func (f *fakeControls) Jump(_ context.Context, id uint64) error {
	return f.record(fmt.Sprintf("jump %d", id))
}

func newTestModel(t *testing.T, appearance string) (*Model, *fakeControls) {
	t.Helper()

	themes, err := theme.Builtin()
	require.NoError(t, err)

	ctrl := &fakeControls{}
	m := NewModel(t.Context(), ctrl, &Options{
		Themes:     themes,
		Theme:      "gofi",
		Appearance: appearance,
		Log:        zerolog.Nop(),
	})

	m.Update(tea.WindowSizeMsg{Width: 37, Height: 12})

	st := designState()
	m.Update(stateMsg(st))

	return m, ctrl
}

// press sends a key and runs the command it returns, returning the resulting message.
func press(t *testing.T, m *Model, key tea.KeyPressMsg) tea.Msg {
	t.Helper()

	_, cmd := m.Update(key)
	if cmd == nil {
		return nil
	}

	return cmd()
}

func keyRune(r rune) tea.KeyPressMsg {
	return tea.KeyPressMsg{Code: r, Text: string(r)}
}

func TestKeysDriveTheController(t *testing.T) {
	t.Parallel()

	m, ctrl := newTestModel(t, "dark")

	keys := []tea.KeyPressMsg{
		{Code: tea.KeySpace},
		keyRune('n'),
		keyRune('p'),
		{Code: tea.KeyRight},
		{Code: tea.KeyLeft, Mod: tea.ModShift},
		keyRune('+'),
		keyRune('-'),
		keyRune('s'),
		keyRune('r'),
	}

	for _, k := range keys {
		press(t, m, k)
	}

	assert.Equal(t, []string{
		"toggle", "next", "prev", "seek 2m12s", "seek 1m37s",
		"volume 0.77", "volume 0.67", "shuffle true", "repeat one",
	}, ctrl.calls)
}

func TestSeekDoesNotGoBelowZero(t *testing.T) {
	t.Parallel()

	m, ctrl := newTestModel(t, "dark")
	m.state.Position = 2 * time.Second

	press(t, m, tea.KeyPressMsg{Code: tea.KeyLeft})
	assert.Equal(t, []string{"seek 0s"}, ctrl.calls)
}

func TestMuteRestoresVolume(t *testing.T) {
	t.Parallel()

	m, ctrl := newTestModel(t, "dark")

	press(t, m, keyRune('m'))
	m.state.Volume = 0
	press(t, m, keyRune('m'))

	assert.Equal(t, []string{"volume 0.00", "volume 0.72"}, ctrl.calls)
}

func TestCursorAndJump(t *testing.T) {
	t.Parallel()

	m, ctrl := newTestModel(t, "dark")

	press(t, m, keyRune('j'))
	press(t, m, tea.KeyPressMsg{Code: tea.KeyDown})
	press(t, m, keyRune('k'))
	assert.Equal(t, 1, m.view.cursor)

	press(t, m, keyRune('G'))
	assert.Equal(t, 11, m.view.cursor, "twelve entries follow the current one")

	press(t, m, keyRune('j'))
	assert.Equal(t, 11, m.view.cursor, "the cursor stops at the end")

	press(t, m, keyRune('g'))
	press(t, m, tea.KeyPressMsg{Code: tea.KeyUp})
	assert.Equal(t, 0, m.view.cursor)

	press(t, m, tea.KeyPressMsg{Code: tea.KeyEnter})
	assert.Equal(t, []string{"jump 2"}, ctrl.calls, "enter plays the first up next entry")

	short := designState()
	short.Queue = short.Queue[:3]

	m.view.cursor = 5
	m.Update(stateMsg(short))
	assert.Equal(t, 1, m.view.cursor, "a shorter queue clamps the cursor")

	empty := playback.State{}
	m.Update(stateMsg(empty))
	assert.Nil(t, press(t, m, tea.KeyPressMsg{Code: tea.KeyEnter}))
}

func TestQuitAndErrors(t *testing.T) {
	t.Parallel()

	m, ctrl := newTestModel(t, "dark")
	ctrl.err = errRefused

	msg := press(t, m, keyRune('n'))
	assert.Equal(t, errMsg{err: errRefused}, msg)

	_, cmd := m.Update(msg)
	assert.Nil(t, cmd)

	assert.Equal(t, tea.QuitMsg{}, press(t, m, keyRune('q')))
	assert.Equal(t, tea.QuitMsg{}, press(t, m, tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl}))
}

func TestViewDrawsTheFrame(t *testing.T) {
	t.Parallel()

	m, _ := newTestModel(t, "dark")

	v := m.View()
	assert.True(t, v.AltScreen)
	assert.Equal(t, "Dissolved Girl · gofi", v.WindowTitle)
	assert.Contains(t, ansi.Strip(v.Content), "UP NEXT")
	assert.Equal(t, 12, strings.Count(v.Content, "\n")+1)

	m.Update(stateMsg(playback.State{}))
	assert.Equal(t, "gofi", m.View().WindowTitle)
}

func TestAppearance(t *testing.T) {
	t.Parallel()

	auto, _ := newTestModel(t, "auto")
	assert.NotNil(t, auto.Init(), "auto asks the terminal for its background")

	dark := auto.palette.base.BG
	auto.Update(tea.BackgroundColorMsg{Color: color.White})
	assert.NotEqual(t, dark, auto.palette.base.BG, "a light terminal gets the light variant")

	forced, _ := newTestModel(t, "light")
	assert.Nil(t, forced.Init())
	forced.Update(tea.BackgroundColorMsg{Color: color.Black})
	assert.NotEqual(t, dark, forced.palette.base.BG, "a forced appearance ignores the terminal")

	unknown := NewModel(t.Context(), &fakeControls{}, &Options{
		Themes:     auto.opts.Themes,
		Theme:      "vaporwave",
		Appearance: "dark",
		Log:        zerolog.Nop(),
	})
	assert.Equal(t, dark, unknown.palette.base.BG, "an unknown theme falls back to gofi")
}

func TestNextRepeat(t *testing.T) {
	t.Parallel()

	assert.Equal(t, playback.RepeatAll, nextRepeat(playback.RepeatOff))
	assert.Equal(t, playback.RepeatOne, nextRepeat(playback.RepeatAll))
	assert.Equal(t, playback.RepeatOff, nextRepeat(playback.RepeatOne))
	assert.Equal(t, playback.RepeatOff, nextRepeat(playback.Repeat(9)))
}
