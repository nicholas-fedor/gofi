// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package prompt

import (
	"context"
	"os"
	"testing"
	"time"
	"unicode/utf16"

	xwindows "github.com/charmbracelet/x/windows"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/sys/windows"
)

// pressed returns the event of a key pressed once.
//
// Parameters:
//   - char: the character the key types.
//
// Returns:
//   - *xwindows.KeyEventRecord: the event.
func pressed(char rune) *xwindows.KeyEventRecord {
	return &xwindows.KeyEventRecord{KeyDown: true, RepeatCount: 1, Char: char}
}

// TestKeyLinePress covers the line a console's keys type:
//   - a key types as it is pressed and not as it is released.
//   - a key held down types several times.
//   - alt types the character whose number was typed, as it is released.
//   - a key without a character, such as shift, types nothing.
//   - a character past the 16 bits of a key comes as two keys.
//   - enter and ctrl+z end the line.
func TestKeyLinePress(t *testing.T) {
	t.Parallel()

	var line keyLine

	high, low := utf16.EncodeRune('🔑')

	for _, key := range []*xwindows.KeyEventRecord{
		pressed('a'),
		{KeyDown: false, RepeatCount: 1, Char: 'a'},
		{KeyDown: true, RepeatCount: 3, Char: 'b'},
		{KeyDown: true, RepeatCount: 1, VirtualKeyCode: windows.VK_MENU},
		{KeyDown: false, RepeatCount: 1, VirtualKeyCode: windows.VK_MENU, Char: 'é'},
		{KeyDown: true, RepeatCount: 1, VirtualKeyCode: windows.VK_SHIFT},
		pressed('\n'),
		pressed(high),
		pressed(low),
	} {
		assert.False(t, line.press(key))
	}

	assert.Equal(t, "abbbé🔑", string(utf16.Decode(line)))
	assert.True(t, line.press(pressed('\r')))
	assert.True(t, line.press(pressed(ctrlZ)))
	assert.Len(t, line, 7, "the keys that end a line are no part of it")
}

// TestAskHiddenEnds covers a wait for a hidden answer on the test's own console that ends with its context.
// The console has its modes back afterwards.
func TestAskHiddenEnds(t *testing.T) {
	t.Parallel()

	console, err := os.OpenFile("CONIN$", os.O_RDWR, 0)
	if err != nil {
		t.Skip("the test has no console")
	}

	t.Cleanup(func() { _ = console.Close() })

	var before, after uint32

	require.NoError(t, windows.GetConsoleMode(windows.Handle(console.Fd()), &before))

	ctx, cancel := context.WithCancelCause(t.Context())
	timer := time.AfterFunc(10*time.Millisecond, func() { cancel(errStopped) })

	defer timer.Stop()

	_, err = readHidden(ctx, console)
	require.ErrorIs(t, err, errStopped)
	require.NoError(t, windows.GetConsoleMode(windows.Handle(console.Fd()), &after))
	assert.Equal(t, before, after)
}
