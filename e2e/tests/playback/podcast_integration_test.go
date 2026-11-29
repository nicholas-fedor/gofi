// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e

package playback_test

import (
	"context"
	"regexp"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/podcasttest"
	"github.com/nicholas-fedor/gofi/e2e/harness"
	"github.com/nicholas-fedor/gofi/e2e/setup"
	"github.com/nicholas-fedor/gofi/e2e/suite"
	"github.com/nicholas-fedor/gofi/e2e/terminal"
)

// resumedAt finds where gofi podcast play says an episode resumed.
var resumedAt = regexp.MustCompile(`at (\d+):(\d\d)\.\n$`)

// TestPodcastResumes covers a podcast from its feed to a resumed episode:
//   - gofi podcast add fetches the feed before gofi starts.
//   - gofi podcast play plays the newest episode in the running gofi from its start.
//   - a pause saves how far it played, which gofi podcast episodes shows.
//   - playing it again resumes it there. gofi opens the episode's file partway through by a
//     byte range.
func TestPodcastResumes(t *testing.T) {
	t.Parallel()

	host := podcasttest.New()
	t.Cleanup(host.Close)

	tui := suite.StartFull(t, "", func(ctx context.Context, sb *harness.Sandbox) error {
		return setup.AddPodcast(ctx, sb, host)
	})
	sb := tui.Term().Sandbox()

	out, err := sb.Run(t.Context(), "", "podcast", "list")
	require.NoError(t, err)
	assert.Contains(t, out, "Night Sounds")
	assert.Contains(t, out, "2 episodes")

	out, err = sb.Run(t.Context(), "", "podcast", "play", "Night Sounds")
	require.NoError(t, err)
	assert.Equal(t, "Playing Owls at Dusk from Night Sounds.\n", out)

	tui.WaitForFunc(t, "the episode playing", func(screen []string) bool {
		return terminal.Contains(screen, "Owls at Dusk") && suite.ElapsedAtLeast(4*time.Second, time.Minute)(screen)
	}, suite.ScreenTimeout)

	_, err = sb.Run(t.Context(), "", "pause")
	require.NoError(t, err)

	var episodes string

	require.Eventually(t, func() bool {
		episodes, err = sb.Run(t.Context(), "", "podcast", "episodes", "Night Sounds")

		return err == nil && regexp.MustCompile(`1 +2026-10-09 +1:00 +at \d+:\d\d +Owls at Dusk`).MatchString(episodes)
	}, suite.ScreenTimeout, 100*time.Millisecond, "the pause saved how far the episode played")
	assert.Regexp(t, `2 +2026-10-02 +1:00 +new +Rain on Tin`, episodes)

	out, err = sb.Run(t.Context(), "", "podcast", "play", "Night Sounds")
	require.NoError(t, err)

	match := resumedAt.FindStringSubmatch(out)
	require.NotNil(t, match, "the episode resumed: %q", out)

	minutes, err := strconv.Atoi(match[1])
	require.NoError(t, err)

	seconds, err := strconv.Atoi(match[2])
	require.NoError(t, err)

	resumed := time.Duration(minutes)*time.Minute + time.Duration(seconds)*time.Second
	assert.Positive(t, resumed)

	tui.WaitForFunc(t, "the episode playing on from where it stopped", func(screen []string) bool {
		return terminal.Contains(screen, "Owls at Dusk") && suite.ElapsedAtLeast(resumed, resumed+20*time.Second)(screen)
	}, suite.ScreenTimeout)

	assert.Positive(t, host.Ranges(), "the resume asked for part of the file")
}
