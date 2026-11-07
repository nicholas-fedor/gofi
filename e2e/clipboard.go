// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e

package e2e

import (
	"context"
	"testing"
	"time"
)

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
