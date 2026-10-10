// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e

package e2e_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/e2e"
	"github.com/nicholas-fedor/gofi/internal/scrobble/listenbrainz/listenbrainztest"
)

// Scrobbling fixtures.
const (
	// scrobbleToken is the ListenBrainz token, distinctive so the test can look for it.
	scrobbleToken = "lb-e2e-token-SECRET-7f3a"
	// listenTimeout covers the 30 s a 40 s track plays before it counts, and the submission.
	listenTimeout = time.Minute
)

// TestScrobbleListenBrainz covers a play through the real binary: gofi scrobble listenbrainz
// login links a fake ListenBrainz with its token in the secrets file, gofi asks for the file's
// passphrase at start because a service is linked, and playing a 40 s track reports it as
// playing now at once and as a listen once 30 s of it played, at the time it started. The Now
// playing view then marks the play sent to ListenBrainz, and names no Last.fm, which is not
// linked. The token turns up nowhere in the data directory or the log, and the status shows
// nothing queued.
func TestScrobbleListenBrainz(t *testing.T) {
	t.Parallel()

	fake := listenbrainztest.New(t, scrobbleToken, "nick")
	album := e2e.Album{Title: "Protection", Artist: "Massive Attack", Year: 1994, Plays: 0, Tracks: []e2e.Track{
		{Title: "Karmacoma", Length: 40 * time.Second},
	}}

	tui := e2e.Start(t, e2e.Options{
		Setup: func(ctx context.Context, sb *e2e.Sandbox) error {
			err := e2e.SeedLibrary(ctx, sb, []e2e.Album{album})
			if err != nil {
				return err
			}

			return e2e.LinkListenBrainz(ctx, sb, scrobbleToken, passphrase)
		},
		Binary: binary, Passphrase: passphrase, Args: nil, Env: []string{e2e.ListenBrainzEnv(fake.URL())},
		Width: fullWidth, Height: fullHeight, Keep: true,
	})

	// The sandbox outlives gofi, for the status and the files to be read after it quits.
	sb := tui.Sandbox()
	t.Cleanup(func() { _ = sb.Remove() })

	tui.WaitFor(t, "Protection", startTimeout)

	started := time.Now()

	tui.Press("enter")
	tui.WaitFor(t, "gofi › Albums › Protection", screenTimeout)
	tui.Press("enter")
	tui.WaitForFunc(t, "Karmacoma playing", containsAll("Now playing", "Karmacoma"), screenTimeout)

	require.Eventually(t, func() bool { return len(fake.Submissions()) >= 1 }, screenTimeout, 50*time.Millisecond,
		"playing now arrives as the track starts")
	assert.Equal(t, "playing_now", fake.Submissions()[0].Type)

	require.Eventually(t, func() bool { return len(fake.Submissions()) >= 2 }, listenTimeout, 100*time.Millisecond,
		"the listen arrives once 30 s played")

	listen := fake.Submissions()[1]
	require.Equal(t, "single", listen.Type)
	require.Len(t, listen.Listens, 1)
	assert.Equal(t, "Massive Attack", listen.Listens[0].Artist)
	assert.Equal(t, "Karmacoma", listen.Listens[0].Title)
	assert.Equal(t, "Protection", listen.Listens[0].Album)
	assert.Equal(t, "gofi", listen.Listens[0].Player)
	assert.InDelta(t, started.Unix(), listen.Listens[0].At, 5, "the listen keeps when it started")
	assert.Len(t, fake.Submissions(), 2, "one play is one listen")

	tui.Press("o")
	tui.WaitForFunc(t, "the listen marked sent", containsAll("gofi › Now playing", "Scrobble    ✓ ListenBrainz"),
		screenTimeout)
	assert.False(t, e2e.Contains(tui.Screen(), "Last.fm"), "Last.fm is not linked")

	tui.Close()

	out, err := sb.Run(t.Context(), "", "scrobble", "status")
	require.NoError(t, err)
	assert.Contains(t, out, "listenbrainz  linked as nick")
	assert.Contains(t, out, "0 queued")

	for _, dir := range []string{sb.Data, sb.State} {
		require.NoError(t, filepath.WalkDir(dir, func(path string, entry os.DirEntry, walkErr error) error {
			if walkErr != nil || entry.IsDir() {
				return walkErr
			}

			data, readErr := os.ReadFile(path)
			require.NoError(t, readErr)
			assert.NotContains(t, string(data), scrobbleToken, "the token is in %s", path)

			return nil
		}))
	}
}
