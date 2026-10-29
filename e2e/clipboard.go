// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e

package e2e

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"regexp"
	"testing"
	"time"
)

var (
	// clipboardSet finds the OSC 52 sequences that set a clipboard, with the text in base64.
	// bubbletea's SetClipboard writes them this way.
	clipboardSet = regexp.MustCompile("\x1b\\]52;[a-z]*;([A-Za-z0-9+/=]*)(?:\x07|\x1b\\\\)")
	// errNoClipboard is returned when gofi has set no clipboard.
	errNoClipboard = errors.New("gofi set no clipboard")
)

// Clipboard returns what gofi last put on the clipboard. It reads the OSC 52 sequences gofi wrote
// to the terminal, which a terminal emulator would hand to the system clipboard.
//
// Returns:
//   - string: the text.
//   - error: a failure when gofi has set no clipboard, or the failure to decode the text.
func (t *Term) Clipboard() (string, error) {
	t.mu.Lock()

	raw := string(t.output)
	t.mu.Unlock()

	return lastClipboard(raw)
}

// WaitClipboard waits until gofi puts text on the clipboard.
//
// Parameters:
//   - ctx: bounds the wait.
//
// Returns:
//   - string: the text.
//   - error: ctx's error when gofi sets no clipboard, or the failure to decode it.
func (t *Term) WaitClipboard(ctx context.Context) (string, error) {
	ticker := time.NewTicker(pollInterval)
	defer ticker.Stop()

	for {
		text, err := t.Clipboard()
		if !errors.Is(err, errNoClipboard) {
			return text, err
		}

		select {
		case <-ctx.Done():
			return "", fmt.Errorf("wait for the clipboard: %w", context.Cause(ctx))
		case <-ticker.C:
		}
	}
}

// Clipboard waits until gofi puts text on the clipboard, failing tb with the screen when it does
// not within timeout.
//
// Parameters:
//   - tb: the test or subtest to fail.
//   - timeout: how long to wait.
//
// Returns:
//   - string: the text.
func (u *TUI) Clipboard(tb testing.TB, timeout time.Duration) string {
	tb.Helper()

	ctx, cancel := context.WithTimeout(tb.Context(), timeout)
	defer cancel()

	text, err := u.term.WaitClipboard(ctx)
	if err != nil {
		tb.Fatalf("read the clipboard: %v\n%s", err, u.term.Text())
	}

	return text
}

// lastClipboard returns the text of the last OSC 52 sequence in a terminal's raw output.
//
// Parameters:
//   - raw: the output, escape sequences and all.
//
// Returns:
//   - string: the text.
//   - error: a failure when the output holds no OSC 52 sequence, or the failure to decode the
//     text.
func lastClipboard(raw string) (string, error) {
	found := clipboardSet.FindAllStringSubmatch(raw, -1)
	if len(found) == 0 {
		return "", errNoClipboard
	}

	text, err := base64.StdEncoding.DecodeString(found[len(found)-1][1])
	if err != nil {
		return "", fmt.Errorf("decode the clipboard: %w", err)
	}

	return string(text), nil
}
