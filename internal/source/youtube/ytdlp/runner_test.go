// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package ytdlp

import (
	"testing"

	"github.com/nicholas-fedor/gofi/internal/source/youtube/ytdlp/toolchain"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestFindRunnerMissing covers looking for yt-dlp on a PATH without it.
func TestFindRunnerMissing(t *testing.T) {
	t.Setenv("PATH", t.TempDir())

	_, err := FindRunner()
	require.ErrorIs(t, err, toolchain.ErrNoYtdlp)
}

// TestInstalledVersionMissing covers asking for the version of yt-dlp on a PATH without it.
func TestInstalledVersionMissing(t *testing.T) {
	t.Setenv("PATH", t.TempDir())

	_, err := InstalledVersion(t.Context())
	require.ErrorIs(t, err, toolchain.ErrNoYtdlp)
}

// TestTailBuffer covers keeping only the end of a long error stream.
func TestTailBuffer(t *testing.T) {
	t.Parallel()

	buf := &tailBuffer{data: nil, limit: 4}

	_, _ = buf.Write([]byte("abc"))
	_, _ = buf.Write([]byte("def"))

	assert.Equal(t, "cdef", buf.String())
}

// TestProbeArgs covers the probe's run. It prints yt-dlp's debug header and ignores the user's
// configuration and plugins. It enables no JavaScript runtime.
func TestProbeArgs(t *testing.T) {
	t.Parallel()

	assert.Equal(t, []string{"--ignore-config", "--no-plugin-dirs", "--verbose", "--no-js-runtimes"}, probeArgs())
}
