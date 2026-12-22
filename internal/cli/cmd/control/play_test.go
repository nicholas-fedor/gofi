// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package control

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/cli/cmd/control/mocks"
)

// TestPlay covers play doing each of these:
//   - resuming without arguments.
//   - playing files.
//   - sending links to the running gofi as they are.
func TestPlay(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	player := mocks.NewMockPlayer(t)
	track := filepath.Join(t.TempDir(), "a.flac")
	require.NoError(t, os.WriteFile(track, nil, 0o600))

	links := []string{"https://youtu.be/dQw4w9WgXcQ", "HTTPS://music.youtube.com/playlist?list=OLAK5uy_x"}

	player.EXPECT().Resume(mock.Anything).Return(nil).Once()
	player.EXPECT().Play(mock.Anything, []string{track}).Return(nil).Once()
	player.EXPECT().PlayLinks(mock.Anything, links).Return(nil).Once()

	require.NoError(t, play(ctx, player, nil))
	require.NoError(t, play(ctx, player, []string{track}))
	require.NoError(t, play(ctx, player, links), "links go to the running gofi as they are")
}

// TestPlayRefusals covers these refusals:
//   - files and links together.
//   - a failed resume, whose error says what failed.
func TestPlayRefusals(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	player := mocks.NewMockPlayer(t)
	player.EXPECT().Resume(mock.Anything).Return(errWrite).Once()

	require.ErrorIs(t, play(ctx, player, []string{"https://youtu.be/dQw4w9WgXcQ", t.TempDir()}), errMixedArgs)
	require.EqualError(t, play(ctx, player, nil), "resume: write refused")
}

// TestAbsolutePaths covers making the paths absolute, in argument order. A relative path starts
// from the working directory, an absolute path stays as it is, and a leading ~ resolves to the home
// directory. Whether each path is there is the running gofi's to find.
func TestAbsolutePaths(t *testing.T) {
	t.Parallel()

	home, err := os.UserHomeDir()
	require.NoError(t, err)

	wd, err := os.Getwd()
	require.NoError(t, err)

	missing := filepath.Join(wd, "music", "missing.flac")

	got, err := absolutePaths([]string{"b", missing, "~/x.flac", "~"})
	require.NoError(t, err)
	assert.Equal(t, []string{
		filepath.Join(wd, "b"), missing, filepath.Join(home, "x.flac"), home,
	}, got)
}
