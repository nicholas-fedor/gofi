// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package doctor

import (
	"context"
	"errors"
	"fmt"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/audio/output"
	"github.com/nicholas-fedor/gofi/internal/doctor"
	"github.com/nicholas-fedor/gofi/internal/ipc"
	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/settings"
)

// openAudio opens the audio device as a [output.Sink] for the doctor check. For auto, it opens an
// output that follows each track's rate where the system has one. Where the system has none, it
// opens the device at the default rate.
//
// Parameters:
//   - ctx: bounds the wait for the device.
//   - opts: the output configuration. A sample rate of 0 stands for auto.
//   - src: the frames the output pulls.
//
// Returns:
//   - output.Sink: the open output, paused.
//   - error: why the device cannot open.
//
//nolint:ireturn // It satisfies [doctor.AudioOpener], which returns the [output.Sink] interface.
func openAudio(ctx context.Context, opts output.Options, src output.FrameSource) (output.Sink, error) {
	if opts.SampleRate <= 0 {
		opts.SampleRate = output.DefaultSampleRate

		following, err := output.OpenFollowing(ctx, opts, src)
		if err == nil {
			return following, nil
		}
	}

	out, err := output.Open(ctx, opts, src)
	if err != nil {
		return nil, fmt.Errorf("probe audio: %w", err)
	}

	return out, nil
}

// askRunning returns how the doctor requests checks of the gofi that runs on a data directory,
// through [session.Running].
//
// Parameters:
//   - dataDir: the data directory override, or "" for the default.
//   - ask: requests the checks, such as [doctor.Remote.Devices].
//
// Returns:
//   - doctor.RunningProbe: the request, which returns [ipc.ErrNotRunning] when no gofi runs.
func askRunning(
	dataDir string, ask func(remote doctor.Remote, ctx context.Context) ([]doctor.Check, error),
) doctor.RunningProbe {
	return func(ctx context.Context) ([]doctor.Check, error) {
		var checks []doctor.Check

		err := session.Running(ctx, dataDir, func(ctx context.Context, client *ipc.Client) error {
			found, err := ask(doctor.Remote{Client: client}, ctx)
			if err != nil {
				return fmt.Errorf("ask the running gofi: %w", err)
			}

			checks = found

			return nil
		})

		return checks, err //nolint:wrapcheck // The doctor checks for ipc.ErrNotRunning as it is.
	}
}

// readSettings returns how the doctor reads the settings of a data directory, through
// [session.ReadSettings].
//
// Parameters:
//   - dataDir: the data directory override, or "" for the default.
//
// Returns:
//   - doctor.Settings: the reader.
func readSettings(dataDir string) doctor.Settings {
	return func(ctx context.Context, fn func(ctx context.Context, cfg settings.Reader) error) error {
		return session.ReadSettings(ctx, dataDir, func(ctx context.Context, cfg settings.Lister) error {
			return fn(ctx, cfg)
		})
	}
}

// listAccounts returns how the doctor lists the sources of a data directory, which it reads without
// the instance lock.
//
// Parameters:
//   - dataDir: the data directory override, or "" for the default.
//
// Returns:
//   - func(context.Context) ([]accounts.Account, error): the listing, empty for a directory gofi has
//     not opened yet.
func listAccounts(dataDir string) func(ctx context.Context) ([]accounts.Account, error) {
	return func(ctx context.Context) ([]accounts.Account, error) {
		sess, err := session.OpenReadOnly(ctx, dataDir)
		if err != nil {
			return nil, err //nolint:wrapcheck // The session says what failed.
		}

		all, err := accounts.List(ctx, sess.Store)

		return all, errors.Join(err, sess.Close())
	}
}
