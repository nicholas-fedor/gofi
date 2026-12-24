// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package doctor

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"sync/atomic"
	"testing"
	"testing/synctest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio/audiotest"
	"github.com/nicholas-fedor/gofi/internal/audio/output"
	"github.com/nicholas-fedor/gofi/internal/ipc"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/settings"
	settingsmocks "github.com/nicholas-fedor/gofi/internal/settings/mocks"
)

// errNoDatabase is the failure of settings that cannot be read.
var errNoDatabase = errors.New("database is locked")

// TestRun covers the report following the settings:
//   - the audio device opens at the audio.sample_rate setting.
//   - the keyring is checked while secrets.backend names it, and fails the report when it does not
//     answer.
//   - the keyring is left alone while the credentials are in the encrypted file.
//   - settings that cannot be read keep their defaults with a warning, and the checks still run.
func TestRun(t *testing.T) {
	t.Parallel()

	tests := []struct {
		// read reads the settings.
		read func(t *testing.T) Settings
		// keyring is the keyring probe's answer.
		keyring error
		// wantErr is the error Run returns, or nil.
		wantErr error
		// name names the case.
		name string
		// wantLines are pieces the report holds.
		wantLines []string
		// wantRate is the sample rate the audio device opens at.
		wantRate int
		// wantProbed reports whether the keyring is probed.
		wantProbed bool
	}{
		{
			name: "settings followed", read: reading("48000", secrets.BackendKeyring), wantRate: 48000,
			wantProbed: true, wantLines: []string{"48000 Hz, stereo", "keyring"},
		},
		{
			name: "keyring down", read: reading("44100", secrets.BackendKeyring), wantRate: 44100,
			keyring: secrets.ErrUnavailable, wantProbed: true, wantErr: errChecksFailed,
			wantLines: []string{"FAIL", "gofi auth init --backend file"},
		},
		{
			name: "encrypted file", read: reading("96000", secrets.BackendFile), wantRate: 96000,
			keyring: secrets.ErrUnavailable, wantProbed: false, wantLines: []string{"not used"},
		},
		{
			name: "settings not read", read: failing, wantRate: output.DefaultSampleRate, wantProbed: true,
			wantLines: []string{"warn  settings", errNoDatabase.Error()},
		},
		{
			name: "rate not a number", read: reading("fast", secrets.BackendFile), wantRate: output.DefaultSampleRate,
			wantProbed: true, wantLines: []string{"warn  settings", "audio.sample_rate"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var (
				rate   atomic.Int64
				probed atomic.Bool
				out    bytes.Buffer
			)

			probes := &Probes{
				Audio: func(_ context.Context, opts output.Options, src output.FrameSource) (output.Sink, error) {
					rate.Store(int64(opts.SampleRate))

					return audiotest.NewSink(src, opts.SampleRate, 10), nil
				},
				Desktop: func(context.Context) (string, error) { return "dunst", nil },
				Keyring: func(context.Context) error {
					probed.Store(true)

					return tt.keyring
				},
				YouTube: noYtdlpHere(),
			}

			err := Run(t.Context(), &out, tt.read(t), probes)
			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
			} else {
				require.NoError(t, err)
			}

			assert.Equal(t, int64(tt.wantRate), rate.Load())
			assert.Equal(t, tt.wantProbed, probed.Load())

			for _, line := range tt.wantLines {
				assert.Contains(t, out.String(), line)
			}
		})
	}
}

// reading returns settings that hold rate and backend.
//
// Parameters:
//   - rate: the audio.sample_rate value.
//   - backend: the secrets.backend value.
//
// Returns:
//   - func(*testing.T) Settings: makes the settings for a test.
func reading(rate, backend string) func(t *testing.T) Settings {
	return func(t *testing.T) Settings {
		t.Helper()

		cfg := settingsmocks.NewMockReader(t)
		cfg.EXPECT().Get(mock.Anything, settings.SampleRateKey).Return(valueOf(t, settings.SampleRateKey, rate), nil).
			Once()
		cfg.EXPECT().Get(mock.Anything, settings.SecretsBackendKey).
			Return(valueOf(t, settings.SecretsBackendKey, backend), nil).Maybe()

		return func(ctx context.Context, fn func(ctx context.Context, cfg settings.Reader) error) error {
			return fn(ctx, cfg)
		}
	}
}

// valueOf returns a setting's value as the settings store it, with its definition.
//
// Parameters:
//   - t: the test.
//   - key: the setting.
//   - text: its text.
//
// Returns:
//   - settings.Value: the value.
func valueOf(t *testing.T, key, text string) settings.Value {
	t.Helper()

	def, err := settings.Builtin().Lookup(key)
	require.NoError(t, err)

	return settings.Value{Text: text, Def: def, Default: false}
}

// failing returns settings that cannot be read at all.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - Settings: settings whose read fails before it starts.
func failing(t *testing.T) Settings {
	t.Helper()

	return func(context.Context, func(ctx context.Context, cfg settings.Reader) error) error {
		return fmt.Errorf("open settings: %w", errNoDatabase)
	}
}

// TestRunAsksRunningGofi covers the audio output and ffmpeg checks while a gofi runs on the data
// directory.
//
// The report shows the running gofi's, and the doctor opens no audio device. The YouTube checks are the
// running gofi's too, or a warning when it does not give them. With no gofi running, the doctor opens
// the device and looks for yt-dlp itself. A running gofi that cannot be asked fails the report, and the
// doctor still opens no device beside it.
func TestRunAsksRunningGofi(t *testing.T) {
	t.Parallel()

	running := []Check{
		{Err: nil, Name: "audio output", Detail: "pulse: Speakers, 48000 Hz, in the running gofi", Warn: ""},
		{Err: nil, Name: "ffmpeg", Detail: "/usr/bin/ffmpeg", Warn: ""},
	}

	tests := []struct {
		// err is the running gofi probe's failure.
		err error
		// youTubeErr is the failure of the running gofi's YouTube checks.
		youTubeErr error
		// wantErr is the error Run returns, or nil.
		wantErr error
		// name names the case.
		name string
		// wantLines are pieces the report holds.
		wantLines []string
		// wantOpened reports whether the doctor opens the audio device itself.
		wantOpened bool
	}{
		{name: "running", wantLines: []string{"in the running gofi", "/usr/bin/ffmpeg", "/opt/yt-dlp 2026.08.19"}},
		{
			name: "running without YouTube checks", youTubeErr: errNoDatabase,
			wantLines: []string{"in the running gofi", "warn  yt-dlp", "not checked: database is locked"},
		},
		{
			name: "not running", err: ipc.ErrNotRunning, wantOpened: true,
			wantLines: []string{"44100 Hz, stereo", "not installed, optional"},
		},
		{
			name: "unreachable", err: errNoDatabase, wantErr: errChecksFailed,
			wantLines: []string{"FAIL  running gofi", errNoDatabase.Error(), "not installed, optional"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var (
				opened atomic.Bool
				out    bytes.Buffer
			)

			probes := &Probes{
				Audio: func(_ context.Context, opts output.Options, src output.FrameSource) (output.Sink, error) {
					opened.Store(true)

					return audiotest.NewSink(src, opts.SampleRate, 10), nil
				},
				Desktop: func(context.Context) (string, error) { return "dunst", nil },
				Keyring: func(context.Context) error { return nil },
				Running: func(context.Context) ([]Check, error) {
					if tt.err != nil {
						return nil, tt.err
					}

					return running, nil
				},
				RunningYouTube: func(context.Context) ([]Check, error) {
					return []Check{{Err: nil, Name: "yt-dlp", Detail: "/opt/yt-dlp 2026.08.19", Warn: ""}}, tt.youTubeErr
				},
				YouTube: noYtdlpHere(),
			}

			err := Run(t.Context(), &out, reading("44100", secrets.BackendKeyring)(t), probes)
			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
			} else {
				require.NoError(t, err)
			}

			assert.Equal(t, tt.wantOpened, opened.Load())

			for _, line := range tt.wantLines {
				assert.Contains(t, out.String(), line)
			}
		})
	}
}

// TestRunUnansweredGofi covers a running gofi that never answers, such as one stuck opening its
// audio output. The doctor gives up on it, fails the report, and opens no audio device beside it.
func TestRunUnansweredGofi(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		hangs := func(ctx context.Context) error {
			<-ctx.Done()

			return fmt.Errorf("reach the running gofi: %w", context.Cause(ctx))
		}

		var out bytes.Buffer

		probes := &Probes{
			Audio: func(context.Context, output.Options, output.FrameSource) (output.Sink, error) {
				assert.Fail(t, "the doctor opens no audio device")

				return nil, errNoDatabase
			},
			Desktop: func(context.Context) (string, error) { return "dunst", nil },
			Keyring: func(context.Context) error { return nil },
			Running: func(ctx context.Context) ([]Check, error) { return nil, hangs(ctx) },
			RunningYouTube: func(context.Context) ([]Check, error) {
				assert.Fail(t, "the doctor asks a gofi that did not answer nothing more")

				return nil, errNoDatabase
			},
			YouTube: noYtdlpHere(),
		}

		read := func(ctx context.Context, _ func(ctx context.Context, cfg settings.Reader) error) error {
			return hangs(ctx)
		}

		require.ErrorIs(t, Run(t.Context(), &out, read, probes), errChecksFailed)
		assert.Contains(t, out.String(), "FAIL  running gofi")
		assert.Contains(t, out.String(), "warn  settings")
	})
}
