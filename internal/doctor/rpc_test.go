// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package doctor

import (
	"context"
	"errors"
	"path/filepath"
	"sync"
	"testing"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio/output"
	"github.com/nicholas-fedor/gofi/internal/doctor/mocks"
	"github.com/nicholas-fedor/gofi/internal/ipc"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/ytdlp/toolchain"
)

// serveDoctor serves the doctor's methods on a socket until the test ends, over player, no ffmpeg, and
// the YouTube checks passed in, and returns a client of them.
//
// Parameters:
//   - t: the test.
//   - player: the running gofi's controller.
//   - youTube: the running gofi's YouTube checks.
//
// Returns:
//   - *ipc.Client: the client, closed when the test ends.
func serveDoctor(t *testing.T, player Player, youTube YouTube) *ipc.Client {
	t.Helper()

	path := filepath.Join(t.TempDir(), "s")
	ln, err := ipc.Listen(t.Context(), path)
	require.NoError(t, err)

	log := zerolog.Nop()
	srv := ipc.NewServer(&ipc.ServerOptions{Log: &log})
	Serve(srv, player, nil, youTube)

	ctx, cancel := context.WithCancel(t.Context())

	var wg sync.WaitGroup

	wg.Go(func() { assert.NoError(t, srv.Serve(ctx, ln)) })

	client, err := ipc.Dial(t.Context(), path)
	require.NoError(t, err)

	t.Cleanup(func() {
		_ = client.Close()
		cancel()
		wg.Wait()
	})

	return client
}

// TestRemoteDevices covers the running gofi's audio output, through the device its player plays
// through now, and ffmpeg, which warns when it found none, crossing the socket. A failure to read
// the state fails the call.
func TestRemoteDevices(t *testing.T) {
	t.Parallel()

	player := mocks.NewMockPlayer(t)
	player.EXPECT().State(mock.Anything).Return(playback.State{
		Output: output.Device{Backend: "pulse: Speakers", Format: "float32", SampleRate: 96_000},
	}, nil).Once()

	checks, err := Remote{Client: serveDoctor(t, player, noYtdlpHere())}.Devices(t.Context())
	require.NoError(t, err)
	require.Len(t, checks, 2)
	assert.Equal(t, "pulse: Speakers, 96000 Hz, stereo, float32, in the running gofi", checks[0].Detail)
	require.NoError(t, checks[0].Err)
	assert.Equal(t, ffmpegCheck(""), checks[1])

	player.EXPECT().State(mock.Anything).Return(playback.State{}, errNoDatabase).Once()

	_, err = Remote{Client: serveDoctor(t, player, noYtdlpHere())}.Devices(t.Context())
	require.ErrorContains(t, err, errNoDatabase.Error())
}

// TestRemoteYouTube covers the running gofi's YouTube checks crossing the socket as they were made
// there, with their warnings.
func TestRemoteYouTube(t *testing.T) {
	t.Parallel()

	running := YouTube{
		Ytdlp: foundTools{ejs: "", tools: toolchain.Toolchain{
			Ytdlp:    toolchain.Tool{Err: nil, Path: "/usr/bin/yt-dlp", Version: "2026.08.19"},
			Runtimes: []toolchain.Runtime{jsRuntime("deno", "2.9.7")}, Failure: errors.New("exit status 1"),
		}},
		Accounts: noYtdlpHere().Accounts,
	}

	checks, err := Remote{Client: serveDoctor(t, mocks.NewMockPlayer(t), running)}.YouTube(t.Context())
	require.NoError(t, err)
	require.Len(t, checks, 3)
	assert.Equal(t, running.Checks(t.Context()), checks)
}

// TestRunningDetail covers describing an output whose sound system and format are empty.
func TestRunningDetail(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "44100 Hz, stereo, in the running gofi", runningDetail(&devicesResult{
		Backend: "", Format: "", Decoder: "", SampleRate: 44_100,
	}))
}
