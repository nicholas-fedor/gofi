// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package ytdlp

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

// TestProbeArgs covers the run that prints yt-dlp's debug header. It ignores the user's configuration
// and plugins, and enables no JavaScript runtime.
func TestProbeArgs(t *testing.T) {
	t.Parallel()

	assert.Equal(t, []string{"--ignore-config", "--no-plugin-dirs", "--verbose", "--no-js-runtimes"}, probeArgs())
}

// TestOutdated covers a version's age, which its first ten characters give. A version is out of date
// once it is more than 90 days old. One without a date never is.
func TestOutdated(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, time.December, 24, 12, 0, 0, 0, time.UTC)

	for version, want := range map[string]bool{
		"2026.12.12":         false,
		"2026.09.26":         false,
		"2026.09.25":         true,
		"2026.12.12.232843":  false,
		"2025.01.15.nightly": true,
		"":                   false,
		"unknown":            false,
		"master-abcdef":      false,
	} {
		assert.Equal(t, want, outdated(version, now), version)
	}
}
