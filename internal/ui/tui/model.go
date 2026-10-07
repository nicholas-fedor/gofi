// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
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
	// err is the error the call returned.
	err error
}

// Options configures [NewModel].
type Options struct {
	// Log receives errors.
	Log zerolog.Logger
	// Theme is the ui.theme setting.
	Theme string
	// Appearance is the ui.appearance setting: auto, dark or light.
	Appearance string
	// Themes are the themes to choose from.
	Themes []*theme.Theme
}

// Model is the root Bubble Tea model.
type Model struct {
	// ctrl receives the playback commands.
	ctrl Controls
	// call turns a controller call into a command that runs outside the update loop.
	call func(fn func(ctx context.Context) error) tea.Cmd
	// log receives errors.
	log zerolog.Logger
	// opts holds the settings the model was built with.
	opts Options
	// palette holds the styles of the current theme.
	palette palette
	// state is the latest playback snapshot.
	state playback.State
	// view is the state of the TUI itself.
	view view
	// detected is the terminal appearance, used when ui.appearance is auto.
	detected theme.Appearance
	// unmuted is the volume to restore when mute ends, or zero when not muted.
	unmuted float64
	// width is the window width in cells.
	width int
	// height is the window height in cells.
	height int
}

const (
	// appName is shown in the title bar and the window title.
	appName = "gofi"
	// fallbackTheme is used when ui.theme names no known theme. It is the theme family named
	// after the app.
	fallbackTheme = appName
	// seekStep is the seek distance of an arrow key.
	seekStep = 5 * time.Second
	// seekJump is the seek distance of a shift+arrow key.
	seekJump = 30 * time.Second
	// volumeStep is how much one volume key press changes the volume.
	volumeStep = 0.05
)

// NewModel returns the root model. Controller calls run with ctx, outside the update loop.
//
// Parameters:
//   - ctx: the context controller calls run with.
//   - ctrl: the controller the model drives.
//   - opts: the theme and appearance settings and the logger.
//
// Returns:
//   - *Model: the model, painted with the chosen theme.
func NewModel(ctx context.Context, ctrl Controls, opts *Options) *Model {
	model := &Model{
		ctrl:     ctrl,
		call:     nil,
		log:      opts.Log,
		opts:     *opts,
		palette:  palette{},
		state:    playback.State{},
		view:     view{cursor: 0},
		detected: theme.Dark,
		unmuted:  0,
		width:    0,
		height:   0,
	}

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
//
// Returns:
//   - tea.Cmd: the background color request, or nil.
func (m *Model) Init() tea.Cmd {
	if m.opts.Appearance == "auto" {
		return tea.RequestBackgroundColor
	}

	return nil
}

// Update handles one message.
//
// Parameters:
//   - msg: the message to handle.
//
// Returns:
//   - tea.Model: the model itself.
//   - tea.Cmd: the command the message starts, or nil.
//
//nolint:ireturn // The [tea.Model] interface requires returning tea.Model.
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
	default:
		// Other messages change nothing.
	}

	return m, nil
}

// View draws the current frame.
//
// Returns:
//   - tea.View: the frame in the alternate screen, with the window title.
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

// adjust handles the keys that seek, change the volume, play from the list or move the cursor.
//
// Parameters:
//   - key: the key press.
//
// Returns:
//   - tea.Cmd: the command the key starts, or nil.
func (m *Model) adjust(key string) tea.Cmd {
	switch key {
	case "left", "right", "shift+left", "shift+right":
		return m.seek(key)
	case "+", "=", "-":
		return m.volume(key)
	case "m":
		return m.mute()
	case "enter":
		return m.jump()
	default:
		m.moveCursor(key)

		return nil
	}
}

// jump plays the up next entry under the cursor.
//
// Returns:
//   - tea.Cmd: the jump command, or nil when the list is empty.
func (m *Model) jump() tea.Cmd {
	next := upNext(&m.state)
	if m.view.cursor >= len(next) {
		return nil
	}

	id := next[m.view.cursor].ID

	return m.call(func(ctx context.Context) error { return m.ctrl.Jump(ctx, id) })
}

// key handles a key press and returns the command it starts, if any.
//
// Parameters:
//   - key: the key press.
//
// Returns:
//   - tea.Cmd: the command the key starts, or nil.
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
	case "s":
		return m.call(func(ctx context.Context) error {
			return m.ctrl.SetShuffle(ctx, !m.state.Shuffle)
		})
	case "r":
		next := nextRepeat(m.state.Repeat)

		return m.call(func(ctx context.Context) error { return m.ctrl.SetRepeat(ctx, next) })
	default:
		return m.adjust(key)
	}
}

// moveCursor handles the list movement keys.
//
// Parameters:
//   - key: the key press. Keys that do not move the cursor are ignored.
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
	default:
		// Other keys leave the cursor where it is.
	}
}

// mute silences output, or restores the volume from before the mute.
//
// Returns:
//   - tea.Cmd: the volume command.
func (m *Model) mute() tea.Cmd {
	target := 0.0

	if m.unmuted > 0 {
		target, m.unmuted = m.unmuted, 0
	} else if m.state.Volume > 0 {
		m.unmuted = m.state.Volume
	}

	return m.call(func(ctx context.Context) error { return m.ctrl.SetVolume(ctx, target) })
}

// repaint picks the theme for the setting and appearance.
func (m *Model) repaint() {
	appearance := m.detected

	switch m.opts.Appearance {
	case "dark":
		appearance = theme.Dark
	case "light":
		appearance = theme.Light
	default:
		// Auto follows the detected terminal appearance.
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

// seek moves the position for an arrow key.
//
// Parameters:
//   - key: the arrow key press.
//
// Returns:
//   - tea.Cmd: the seek command.
func (m *Model) seek(key string) tea.Cmd {
	step := map[string]time.Duration{
		"left": -seekStep, "right": seekStep, "shift+left": -seekJump, "shift+right": seekJump,
	}[key]
	target := max(m.state.Position+step, 0)

	return m.call(func(ctx context.Context) error { return m.ctrl.Seek(ctx, target) })
}

// setState stores a snapshot, keeps the cursor in range and logs new playback errors.
//
// Parameters:
//   - st: the new playback snapshot.
func (m *Model) setState(st *playback.State) {
	if st.Err != nil && !errors.Is(st.Err, m.state.Err) {
		m.log.Error().Err(st.Err).Msg("playback")
	}

	m.state = *st
	m.view.cursor = min(m.view.cursor, max(len(upNext(&m.state))-1, 0))
}

// volume changes the volume for a volume key, and ends mute.
//
// Parameters:
//   - key: the volume key press.
//
// Returns:
//   - tea.Cmd: the volume command.
func (m *Model) volume(key string) tea.Cmd {
	step := volumeStep
	if key == "-" {
		step = -volumeStep
	}

	target := min(max(m.state.Volume+step, 0), 1)

	m.unmuted = 0

	return m.call(func(ctx context.Context) error { return m.ctrl.SetVolume(ctx, target) })
}

// nextRepeat cycles off, all, one.
//
// Parameters:
//   - mode: the current repeat mode.
//
// Returns:
//   - playback.Repeat: the mode after mode.
func nextRepeat(mode playback.Repeat) playback.Repeat {
	switch mode {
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
