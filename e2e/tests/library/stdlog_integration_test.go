// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e

package library_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fixture"
	"github.com/nicholas-fedor/gofi/e2e/harness"
	"github.com/nicholas-fedor/gofi/e2e/suite"
)

// hiResFixture is a FLAC file at 176.4 kHz, tagged as Down by 311 from 311. Each of its frames
// makes the FLAC decoder print a warning with the standard logger.
const hiResFixture = "internal/audio/testdata/s16-176k-silence.flac"

// flacWarning is a part of the FLAC decoder's warning.
const flacWarning = "parseHeader"

// TestLibraryWarningsStayOffScreen covers playing a track whose decoder prints with the
// standard logger: the warning never reaches the screen, and the log holds it once.
func TestLibraryWarningsStayOffScreen(t *testing.T) {
	t.Parallel()

	root, err := fixture.ModuleRoot()
	require.NoError(t, err)

	data, err := os.ReadFile(filepath.Join(root, hiResFixture))
	require.NoError(t, err)

	tui := suite.StartFull(t, "", func(ctx context.Context, sb *harness.Sandbox) error {
		dir := filepath.Join(sb.Music, "311", "311")

		err := os.MkdirAll(dir, 0o700)
		if err == nil {
			err = os.WriteFile(filepath.Join(dir, "01 Down.flac"), data, 0o600)
		}

		if err != nil {
			return err
		}

		_, err = sb.Run(ctx, "", "local", "scan")

		return err
	})

	tui.Press("enter")
	tui.WaitFor(t, "gofi › Albums › 311", suite.ScreenTimeout)
	tui.Press("enter")
	tui.WaitForFunc(t, "Down playing", suite.ElapsedAtLeast(time.Second, 3*time.Second), suite.ScreenTimeout)

	assert.NotContains(t, tui.Term().Text(), flacWarning)
	assert.Contains(t, tui.Term().Text(), "Down")
	assert.Equal(t, 1, strings.Count(tui.Term().Sandbox().Log(), flacWarning), "the log holds the warning once")
}
