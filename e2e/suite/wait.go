// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e

package suite

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/harness"
)

// The waits for the log.
const (
	// WatchTimeout covers the watch's debounce, the rescan, and the frame that lists its albums.
	WatchTimeout = 15 * time.Second
	// logPoll is how often WaitLog reads the log.
	logPoll = 50 * time.Millisecond
)

// WaitLog waits until the gofi log holds text, failing the test with the log when it does not
// within timeout.
//
// Parameters:
//   - t: the test.
//   - sb: the sandbox gofi runs in.
//   - text: the text to wait for.
//   - timeout: the longest wait.
func WaitLog(t *testing.T, sb *harness.Sandbox, text string, timeout time.Duration) {
	t.Helper()

	deadline := time.Now().Add(timeout)

	for !strings.Contains(sb.Log(), text) {
		if time.Now().After(deadline) {
			t.Fatalf("the log never said %q:\n%s", text, sb.Log())
		}

		time.Sleep(logPoll)
	}
}

// NoLeaks quits gofi. Then it checks that the screen, the log, and the files of the sandbox contain
// none of the credentials. The database and the caches are among those files.
//
// Parameters:
//   - t: the test.
//   - tui: the running gofi, which is quit.
//   - credentials: the values to look for.
func NoLeaks(t *testing.T, tui *harness.TUI, credentials ...string) {
	t.Helper()

	tui.Close()

	output, log := tui.Term().Output(), tui.Term().Sandbox().Log()
	for _, credential := range credentials {
		assert.NotContains(t, output, credential, "no credential reaches the screen")
		assert.NotContains(t, log, credential, "no credential reaches the log")
	}

	leaks, err := tui.Term().Sandbox().Leaks(credentials...)
	require.NoError(t, err)
	assert.Empty(t, leaks, "no credential reaches a file of the sandbox")
}
