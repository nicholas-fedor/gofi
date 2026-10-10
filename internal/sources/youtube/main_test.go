// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

import (
	"os"
	"testing"
)

// TestMain runs the test binary as the fake yt-dlp when a test starts it as one, through the
// command factory fakeCommand builds, and runs the tests otherwise. No test runs the real
// yt-dlp or reaches YouTube.
func TestMain(m *testing.M) {
	if config := os.Getenv(fakeEnv); config != "" {
		os.Exit(runFake(config, os.Getenv(fakeAsEnv), os.Args[1:]))
	}

	os.Exit(m.Run())
}
