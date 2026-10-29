// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package ytdlp_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"
	"testing/iotest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	youtubekind "github.com/nicholas-fedor/gofi/internal/source/kinds/youtube"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/ytdlp"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/ytdlp/ytdlptest"
)

// TestMain runs the test binary as the fake yt-dlp when a test's runner starts it as one, and
// runs the tests otherwise.
func TestMain(m *testing.M) {
	if code, faking := ytdlptest.AnswerRun(); faking {
		os.Exit(code)
	}

	os.Exit(m.Run())
}

// TestRunnerOutput covers a run's output. What yt-dlp prints comes back whole, and the
// arguments reach it as given. A failed run gives a RunError with yt-dlp's last error line and
// the kind of failure it names. The line's links are cut to their hosts.
func TestRunnerOutput(t *testing.T) {
	t.Parallel()

	// cases lists a fake's answer with what the run gives.
	cases := []struct {
		name    string
		rule    ytdlptest.Rule
		want    string
		message string
		kind    error
	}{
		{name: "printed", rule: ytdlptest.Rule{Match: "", Stdout: "hello\n"}, want: "hello\n"},
		{
			name: "unavailable",
			rule: ytdlptest.Rule{
				Match: "", Exit: 1,
				Stderr: "WARNING: [youtube] fallback\nERROR: [youtube] abcdefghijk: Video unavailable. " +
					"See https://rr1---sn-x.googlevideo.com/videoplayback?sig=SECRET for more\n",
			},
			message: "[youtube] abcdefghijk: Video unavailable. See https://rr1---sn-x.googlevideo.com for more",
			kind:    ytdlp.ErrUnavailable,
		},
		{
			name:    "bot check",
			rule:    ytdlptest.Rule{Match: "", Exit: 1, Stderr: "ERROR: [youtube] abc: Sign in to confirm you're not a bot\n"},
			message: "[youtube] abc: Sign in to confirm you're not a bot",
			kind:    ytdlp.ErrSignIn,
		},
		{
			name:    "no error line",
			rule:    ytdlptest.Rule{Match: "", Exit: 2, Stderr: "Usage: yt-dlp [OPTIONS] URL\n\x1b[0;31mbad option\x1b[0m\n"},
			message: "[0;31mbad option[0m",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			yt := ytdlptest.New(t, tc.rule)

			out, err := yt.Runner().Output(t.Context(), []string{"--flag", "--", "https://youtu.be/x"})
			if tc.message == "" {
				require.NoError(t, err)
				assert.Equal(t, tc.want, string(out))
				assert.Equal(t, [][]string{{"--flag", "--", "https://youtu.be/x"}}, yt.Runs(t))

				return
			}

			runErr, ok := errors.AsType[*ytdlp.RunError](err)
			require.True(t, ok, "a RunError: %v", err)
			assert.Equal(t, tc.message, runErr.Message)
			assert.NotContains(t, err.Error(), "SECRET")

			if tc.kind != nil {
				require.ErrorIs(t, err, tc.kind)
			} else {
				require.NotErrorIs(t, err, ytdlp.ErrUnavailable)
				require.NotErrorIs(t, err, ytdlp.ErrSignIn)
			}
		})
	}
}

// TestRunnerLimits covers a run that prints more than gofi reads, which is killed, and one that
// outlives its context, which is killed and reports the context's end.
func TestRunnerLimits(t *testing.T) {
	t.Parallel()

	t.Run("too much output", func(t *testing.T) {
		t.Parallel()

		yt := ytdlptest.New(t, ytdlptest.Rule{Match: "", Flood: ytdlp.OutputLimit + 1})

		_, err := yt.Runner().Output(t.Context(), []string{"--"})
		require.ErrorIs(t, err, ytdlp.ErrOutputTooLarge)
	})

	t.Run("context ends", func(t *testing.T) {
		t.Parallel()

		yt := ytdlptest.New(t, ytdlptest.Rule{Match: "", Sleep: "1m"})

		ctx, cancel := context.WithTimeout(t.Context(), 200*time.Millisecond)
		defer cancel()

		start := time.Now()
		_, err := yt.Runner().Output(ctx, []string{"--"})

		require.ErrorIs(t, err, context.DeadlineExceeded)
		assert.Less(t, time.Since(start), 10*time.Second, "the run was killed")
	})
}

// TestRunnerVersion covers asking yt-dlp for its version, and describing a failed start.
func TestRunnerVersion(t *testing.T) {
	t.Parallel()

	yt := ytdlptest.New(t, ytdlptest.Rule{Match: "--version", Stdout: "2026.08.19\n"})

	version, err := yt.Runner().Version(t.Context())
	require.NoError(t, err)
	assert.Equal(t, "2026.08.19", version)
	assert.Equal(t, "/fake/yt-dlp", yt.Runner().Path())

	missing := ytdlp.NewRunner("/no/such/yt-dlp", exec.CommandContext)

	_, err = missing.Version(t.Context())
	require.Error(t, err)
}

// pipeArgs are the arguments of a download to yt-dlp's output.
var pipeArgs = []string{"--format", "251", "--output", "-", "--", "https://www.youtube.com/watch?v=abcdefghijk"}

// download writes the bytes a fake download prints, enough to take several reads.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - []byte: the bytes.
//   - string: the file that holds them, for the fake to print.
func download(t *testing.T) ([]byte, string) {
	t.Helper()

	data := bytes.Repeat([]byte("gofi-download-"), 20000)
	path := filepath.Join(t.TempDir(), "download")
	require.NoError(t, os.WriteFile(path, data, 0o600))

	return data, path
}

// TestPipe covers the download yt-dlp writes to its output. It reads whole and ends with a bare
// io.EOF. A failed download ends with yt-dlp's error. Closing a download that still runs kills
// it.
func TestPipe(t *testing.T) {
	t.Parallel()

	t.Run("whole", func(t *testing.T) {
		t.Parallel()

		data, path := download(t)
		yt := ytdlptest.New(t, ytdlptest.Rule{Match: "--output -", Cat: path})

		body, err := yt.Runner().Pipe(t.Context(), pipeArgs, nil)
		require.NoError(t, err)

		require.NoError(t, iotest.TestReader(body, data))
		require.NoError(t, body.Close())
	})

	t.Run("failed", func(t *testing.T) {
		t.Parallel()

		yt := ytdlptest.New(t, ytdlptest.Rule{Match: "", Stdout: "part", Exit: 1, Stderr: "ERROR: HTTP Error 403: Forbidden\n"})

		body, err := yt.Runner().Pipe(t.Context(), pipeArgs, nil)
		require.NoError(t, err)

		data, err := io.ReadAll(body)
		assert.Equal(t, "part", string(data))

		runErr, ok := errors.AsType[*ytdlp.RunError](err)
		require.True(t, ok, "a RunError: %v", err)
		assert.Equal(t, "HTTP Error 403: Forbidden", runErr.Message)
		require.NoError(t, body.Close())
	})

	t.Run("closed while running", func(t *testing.T) {
		t.Parallel()

		yt := ytdlptest.New(t, ytdlptest.Rule{Match: "", Sleep: "1m"})

		body, err := yt.Runner().Pipe(t.Context(), pipeArgs, nil)
		require.NoError(t, err)

		start := time.Now()

		require.NoError(t, body.Close())
		assert.Less(t, time.Since(start), 10*time.Second, "closing killed yt-dlp")
	})

	t.Run("input", func(t *testing.T) {
		t.Parallel()

		data, path := download(t)
		yt := ytdlptest.New(t, ytdlptest.Rule{Match: "--load-info-json -", Cat: path})

		args := []string{"--format", "251", "--load-info-json", "-", "--output", "-"}

		body, err := yt.Runner().Pipe(t.Context(), args, []byte(`{"id":"x"}`))
		require.NoError(t, err)

		require.NoError(t, iotest.TestReader(body, data))
		require.NoError(t, body.Close())
		assert.JSONEq(t, `{"id":"x"}`, yt.Input(t), "yt-dlp read the info on its input")
	})

	t.Run("no program", func(t *testing.T) {
		t.Parallel()

		_, err := ytdlp.NewRunner("/no/such/yt-dlp", exec.CommandContext).Pipe(t.Context(), []string{"--"}, nil)
		require.Error(t, err)
	})
}

// errNotOnPath is what the tests' lookups return for a program they do not hold.
var errNotOnPath = errors.New("not on the PATH")

// lookIn returns a lookup that finds only the programs named, under /fake.
//
// Parameters:
//   - names: the programs on the fake PATH.
//
// Returns:
//   - ytdlp.LookFunc: the lookup.
func lookIn(names ...string) ytdlp.LookFunc {
	return func(file string) (string, error) {
		if slices.Contains(names, file) {
			return "/fake/" + file, nil
		}

		return "", errNotOnPath
	}
}

// TestProbe covers what gofi doctor finds. It finds yt-dlp's version and the yt-dlp-ejs it
// loads. It finds each runtime on the PATH in yt-dlp's order with its version. QuickJS is found
// but not run. Node 20 is too old and Bun 1.4.2 too new.
func TestProbe(t *testing.T) {
	t.Parallel()

	yt := ytdlptest.New(t,
		ytdlptest.Rule{Match: "as=yt-dlp --version", Stdout: "2026.08.19\n"},
		ytdlptest.Rule{
			Match: "as=yt-dlp --ignore-config --no-plugin-dirs --verbose", Exit: 2,
			Stderr: "[debug] yt-dlp version stable@2026.08.19\n" +
				"[debug] Optional libraries: Cryptodome-3.23.0, certifi-2026.07.22, yt_dlp_ejs-0.8.0\n" +
				"yt-dlp: error: You must provide at least one URL.\n",
		},
		ytdlptest.Rule{Match: "as=deno --version", Stdout: "deno 2.9.7 (stable, release, x86_64-unknown-linux-gnu)\nv8 15.0\n"},
		ytdlptest.Rule{Match: "as=node --version", Stdout: "v20.11.0\n"},
		ytdlptest.Rule{Match: "as=bun --version", Stdout: "1.4.2\n"},
	)

	found := ytdlp.ProbeWith(t.Context(), lookIn("yt-dlp", "deno", "node", "qjs", "bun"), yt.Command())

	require.NoError(t, found.Ytdlp.Err)
	assert.Equal(t, youtubekind.Tool{Err: nil, Path: "/fake/yt-dlp", Version: "2026.08.19"}, found.Ytdlp)
	assert.Equal(t, "0.8.0", found.EJS)

	require.Len(t, found.Runtimes, 4)

	names := make([]string, 0, len(found.Runtimes))
	for _, rt := range found.Runtimes {
		names = append(names, rt.Name+" "+rt.Version)
	}

	assert.Equal(t, []string{"deno 2.9.7", "node 20.11.0", "quickjs ", "bun 1.4.2"}, names)
	assert.False(t, found.Runtimes[0].TooOld())
	assert.True(t, found.Runtimes[1].TooOld())
	assert.False(t, found.Runtimes[2].TooOld(), "an unread version is not too old")
	assert.True(t, found.Runtimes[3].TooNew())
	assert.False(t, found.Runtimes[0].TooNew())
	assert.Len(t, yt.Runs(t), 5, "yt-dlp twice and three runtimes once each, QuickJS never")
}

// TestProbeMissing covers a PATH without yt-dlp or any runtime, and a runtime whose --version
// prints nothing gofi reads.
func TestProbeMissing(t *testing.T) {
	t.Parallel()

	found := ytdlp.ProbeWith(t.Context(), lookIn(), exec.CommandContext)

	require.ErrorIs(t, found.Ytdlp.Err, youtubekind.ErrNoYtdlp)
	assert.Empty(t, found.EJS)
	assert.Empty(t, found.Runtimes)

	yt := ytdlptest.New(t, ytdlptest.Rule{Match: "as=yt-dlp --version", Stdout: "2026.08.19\n"},
		ytdlptest.Rule{Match: "as=yt-dlp", Exit: 2}, ytdlptest.Rule{Match: "as=node", Stdout: "node, version unknown\n"})

	found = ytdlp.ProbeWith(t.Context(), lookIn("yt-dlp", "node"), yt.Command())

	assert.Empty(t, found.EJS, "yt-dlp lists no yt-dlp-ejs")
	require.Len(t, found.Runtimes, 1)
	require.ErrorIs(t, found.Runtimes[0].Err, ytdlp.ErrNoVersion)
}
