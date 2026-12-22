// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package equalizer

import (
	"context"
	"errors"
	"sync"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio/eq"
	"github.com/nicholas-fedor/gofi/internal/playback/equalizer"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
)

// errFull is the failure the fake settings return while they refuse writes.
var errFull = errors.New("disk full")

// fakeSettings keeps gofi's settings as text in memory.
type fakeSettings struct {
	// texts are the stored settings by key. A key without one reads as its default.
	texts map[string]string
	// refuse reports whether every write fails.
	refuse bool
	// mu guards texts and refuse, since the writes run outside the update loop.
	mu sync.Mutex
}

var _ Settings = (*fakeSettings)(nil)

// Get returns a setting's stored text, or its default.
//
// Parameters:
//   - key: the setting's key.
//
// Returns:
//   - settings.Value: the value.
//   - error: that no setting has the key.
func (f *fakeSettings) Get(_ context.Context, key string) (settings.Value, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	def, err := settings.Builtin().Lookup(key)
	if err != nil {
		return settings.Value{}, err
	}

	text, ok := f.texts[key]
	if !ok {
		return settings.Value{Text: def.Default, Def: def, Default: true}, nil
	}

	return settings.Value{Text: text, Def: def, Default: false}, nil
}

// Set stores a setting's text as the registry checks it, or fails while writes are refused.
//
// Parameters:
//   - key: the setting's key.
//   - args: the value's arguments.
//
// Returns:
//   - settings.Value: the value as stored.
//   - error: the refusal, or why the value is not valid.
func (f *fakeSettings) Set(_ context.Context, key string, args []string) (settings.Value, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	if f.refuse {
		return settings.Value{}, errFull
	}

	def, err := settings.Builtin().Lookup(key)
	if err != nil {
		return settings.Value{}, err
	}

	text, err := def.Parse(args)
	if err != nil {
		return settings.Value{}, err
	}

	f.texts[key] = text

	return settings.Value{Text: text, Def: def, Default: false}, nil
}

// newFakeSettings returns empty settings, which read as their defaults.
//
// Returns:
//   - *fakeSettings: the settings.
func newFakeSettings() *fakeSettings {
	return &fakeSettings{texts: map[string]string{}, refuse: false, mu: sync.Mutex{}}
}

// stored reads the equalizer's setting from the settings.
//
// Parameters:
//   - t: the test.
//   - cfg: the settings.
//
// Returns:
//   - equalizer.Setting: the setting.
func stored(t *testing.T, cfg Settings) equalizer.Setting {
	t.Helper()

	set, err := equalizer.Read(t.Context(), cfg)
	require.NoError(t, err)

	return set
}

// opened returns the dialog over empty settings, opened on a setting.
//
// Parameters:
//   - t: the test.
//   - set: the setting the dialog opens on.
//
// Returns:
//   - *equalizerDialog: the dialog.
//   - *fakeSettings: the settings it stores in.
func opened(t *testing.T, set equalizer.Setting) (*equalizerDialog, *fakeSettings) {
	t.Helper()

	cfg := newFakeSettings()

	return newDialog(newWriter(cfg), designtest.Run(t), set), cfg
}

// flat is the equalizer off with a flat curve.
var flat = equalizer.Setting{Curve: eq.Curve{Gains: [eq.Bands]float64{}, Preamp: 0}, On: false}

// run runs a command, and each command of its batch, and returns their messages.
//
// Parameters:
//   - cmd: the command, or nil.
//
// Returns:
//   - []tea.Msg: the messages.
func run(cmd tea.Cmd) []tea.Msg {
	if cmd == nil {
		return nil
	}

	msg := cmd()
	if batch, ok := msg.(tea.BatchMsg); ok {
		var msgs []tea.Msg
		for _, each := range batch {
			msgs = append(msgs, run(each)...)
		}

		return msgs
	}

	return []tea.Msg{msg}
}

// TestNewDialog covers the dialog as it opens. The focus is on the sliders at the preamp, and the
// setting it opened on shows. It takes no other message.
func TestNewDialog(t *testing.T) {
	t.Parallel()

	d, _ := opened(t, flat)
	assert.Equal(t, slidersControl, d.focus.At)
	assert.Equal(t, 0, d.slider)
	assert.Equal(t, flat, d.set)

	cmd, closed, ok := d.Land(writtenMsg{err: nil})
	assert.Nil(t, cmd)
	assert.False(t, closed)
	assert.False(t, ok, "the spec takes the writes in")
	assert.Nil(t, d.Paste("6"))
	d.Release()
}

// TestSetGain covers moving a slider. The gain stays within ±12 dB. A change turns the equalizer on
// and stores the setting, and a gain that does not change stores nothing.
func TestSetGain(t *testing.T) {
	t.Parallel()

	d, cfg := opened(t, flat)

	assert.Equal(t, []tea.Msg{writtenMsg{err: nil}}, run(d.setGain(3, 20)))
	assert.InDelta(t, 12.0, d.gain(3), 0)
	assert.True(t, d.set.On)
	assert.Equal(t, d.set, stored(t, cfg))

	assert.Nil(t, d.setGain(3, 15), "the gain is at its most already")

	run(d.setGain(0, -20))
	assert.InDelta(t, -12.0, d.gain(0), 0, "the preamp too")
	assert.Equal(t, d.set, stored(t, cfg))
}
