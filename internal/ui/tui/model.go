// Copyright (c) 2026 - Nicholas Fedor <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package tui is gofi's terminal interface. It draws the locked Penpot design and drives the
// playback controller.
package tui

import (
	"context"
	"errors"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/rs/zerolog"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
)

const (
	// appName is shown in the title bar and the window title.
	appName = "gofi"
	// fallbackTheme is used when ui.theme names no known theme. It is the theme family named
	// after the app.
	fallbackTheme = appName
	// seekStep and seekJump are the arrow and shift+arrow seek distances.
	seekStep = 5 * time.Second
	seekJump = 30 * time.Second
	// volumeStep is how much one volume key press changes the volume.
	volumeStep = 0.05
)

// Controls is the part of the playback controller the TUI drives.
type Controls interface {
	Toggle(ctx context.Context) error
	Next(ctx context.Context) error
	Prev(ctx context.Context) error
	Seek(ctx context.Context, pos time.Duration) error
	SetVolume(ctx context.Context, volume float64) error
	SetRepeat(ctx context.Context, mode playback.Repeat) error
	SetShuffle(ctx context.Context, on bool) error
	Jump(ctx context.Context, id uint64) error
}

// stateMsg delivers a new playback snapshot.
type stateMsg playback.State

// errMsg reports a failed controller call.
type errMsg struct {
	err error
}

// Options configures [NewModel].
type Options struct {
	// Themes are the themes to choose from.
	Themes []*theme.Theme
	// Theme is the ui.theme setting.
	Theme string
	// Appearance is the ui.appearance setting: auto, dark or light.
	Appearance string
	// Log receives errors.
	Log zerolog.Logger
}

// Model is the root Bubble Tea model.
type Model struct {
	ctrl     Controls
	call     func(fn func(ctx context.Context) error) tea.Cmd
	log      zerolog.Logger
	opts     Options
	palette  palette
	state    playback.State
	view     view
	detected theme.Appearance
	unmuted  float64
	width    int
	height   int
}

// NewModel returns the root model. Controller calls run with ctx, outside the update loop.
func NewModel(ctx context.Context, ctrl Controls, opts *Options) *Model {
	model := &Model{ctrl: ctrl, opts: *opts, log: opts.Log, detected: theme.Dark}
	model.call = func(fn func(ctx context.Context) error) tea.Cmd {
		return func() tea.Msg {
			err := fn(ctx)
			if err != nil {
				return errMsg{err: err}
			}

			return nil
		}
	}

	model.repaint()

	return model
}

// Init asks the terminal for its background color when the appearance follows it.
func (m *Model) Init() tea.Cmd {
	if m.opts.Appearance == "auto" {
		return tea.RequestBackgroundColor
	}

	return nil
}

// Update handles one message.
func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
	case tea.BackgroundColorMsg:
		m.detected = theme.Light
		if msg.IsDark() {
			m.detected = theme.Dark
		}

		m.repaint()
	case stateMsg:
		st := playback.State(msg)
		m.setState(&st)
	case errMsg:
		m.log.Warn().Err(msg.err).Msg("playback command failed")
	case tea.KeyPressMsg:
		// key updates the model, so run it before returning the model.
		cmd := m.key(msg.String())

		return m, cmd
	}

	return m, nil
}

// View draws the current frame.
func (m *Model) View() tea.View {
	frame := render(m.width, m.height, &m.state, &m.view, &m.palette)

	out := tea.NewView(frame.Render())
	out.AltScreen = true
	out.WindowTitle = appName

	if item, ok := current(&m.state); ok {
		out.WindowTitle = item.Title + separator + appName
	}

	return out
}

// setState stores a snapshot, keeps the cursor in range and logs new playback errors.
func (m *Model) setState(st *playback.State) {
	if st.Err != nil && !errors.Is(st.Err, m.state.Err) {
		m.log.Error().Err(st.Err).Msg("playback")
	}

	m.state = *st
	m.view.cursor = min(m.view.cursor, max(len(upNext(&m.state))-1, 0))
}

// key handles a key press and returns the command it starts, if any.
func (m *Model) key(key string) tea.Cmd {
	switch key {
	case "q", "ctrl+c":
		return tea.Quit
	case "space":
		return m.call(m.ctrl.Toggle)
	case "n":
		return m.call(m.ctrl.Next)
	case "p":
		return m.call(m.ctrl.Prev)
	case "left", "right", "shift+left", "shift+right":
		return m.seek(key)
	case "+", "=", "-":
		return m.volume(key)
	case "m":
		return m.mute()
	case "s":
		return m.call(func(ctx context.Context) error {
			return m.ctrl.SetShuffle(ctx, !m.state.Shuffle)
		})
	case "r":
		next := nextRepeat(m.state.Repeat)

		return m.call(func(ctx context.Context) error { return m.ctrl.SetRepeat(ctx, next) })
	case "enter":
		return m.jump()
	default:
		m.moveCursor(key)

		return nil
	}
}

// seek moves the position for an arrow key.
func (m *Model) seek(key string) tea.Cmd {
	step := map[string]time.Duration{
		"left": -seekStep, "right": seekStep, "shift+left": -seekJump, "shift+right": seekJump,
	}[key]
	target := max(m.state.Position+step, 0)

	return m.call(func(ctx context.Context) error { return m.ctrl.Seek(ctx, target) })
}

// volume changes the volume for a volume key, and ends mute.
func (m *Model) volume(key string) tea.Cmd {
	step := volumeStep
	if key == "-" {
		step = -volumeStep
	}

	target := min(max(m.state.Volume+step, 0), 1)
	m.unmuted = 0

	return m.call(func(ctx context.Context) error { return m.ctrl.SetVolume(ctx, target) })
}

// mute silences output, or restores the volume from before the mute.
func (m *Model) mute() tea.Cmd {
	target := 0.0

	if m.unmuted > 0 {
		target, m.unmuted = m.unmuted, 0
	} else if m.state.Volume > 0 {
		m.unmuted = m.state.Volume
	}

	return m.call(func(ctx context.Context) error { return m.ctrl.SetVolume(ctx, target) })
}

// jump plays the up next entry under the cursor.
func (m *Model) jump() tea.Cmd {
	next := upNext(&m.state)
	if m.view.cursor >= len(next) {
		return nil
	}

	id := next[m.view.cursor].ID

	return m.call(func(ctx context.Context) error { return m.ctrl.Jump(ctx, id) })
}

// moveCursor handles the list movement keys.
func (m *Model) moveCursor(key string) {
	last := max(len(upNext(&m.state))-1, 0)

	switch key {
	case "j", "down":
		m.view.cursor = min(m.view.cursor+1, last)
	case "k", "up":
		m.view.cursor = max(m.view.cursor-1, 0)
	case "g", "home":
		m.view.cursor = 0
	case "G", "end":
		m.view.cursor = last
	}
}

// repaint picks the theme for the setting and appearance.
func (m *Model) repaint() {
	appearance := m.detected

	switch m.opts.Appearance {
	case "dark":
		appearance = theme.Dark
	case "light":
		appearance = theme.Light
	}

	chosen, err := theme.Resolve(m.opts.Themes, m.opts.Theme, appearance)
	if err != nil {
		m.log.Warn().Err(err).Msg("using the gofi theme")

		chosen, err = theme.Resolve(m.opts.Themes, fallbackTheme, appearance)
		if err != nil {
			return
		}
	}

	m.palette = newPalette(chosen)
}

// nextRepeat cycles off, all, one.
func nextRepeat(r playback.Repeat) playback.Repeat {
	switch r {
	case playback.RepeatOff:
		return playback.RepeatAll
	case playback.RepeatAll:
		return playback.RepeatOne
	case playback.RepeatOne:
		return playback.RepeatOff
	default:
		return playback.RepeatOff
	}
}
