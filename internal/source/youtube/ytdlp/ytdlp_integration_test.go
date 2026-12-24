// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package ytdlp_test

import (
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"testing"
	"testing/iotest"
	"time"

	"github.com/nicholas-fedor/gofi/internal/source/youtube/ytdlp/toolchain"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/ytdlptest"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/refusal"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/ytdlp"
)

// TestMain runs the test binary as the fake yt-dlp when a test's runner starts it as one, and runs
// the tests otherwise.
func TestMain(m *testing.M) {
	if code, faking := ytdlptest.AnswerRun(); faking {
		os.Exit(code)
	}

	os.Exit(m.Run())
}

// TestRunnerRead covers a run whose JSON gofi reads. yt-dlp receives the arguments as given. A failed run
// gives an error with the kind of failure it is and yt-dlp's last error line, whose links are cut to
// their hosts.
func TestRunnerRead(t *testing.T) {
	t.Parallel()

	// cases lists a fake's answer with what the run gives.
	cases := []struct {
		name    string
		rule    ytdlptest.Rule
		want    string
		message string
		kind    error
	}{
		{name: "printed", rule: ytdlptest.Rule{Match: "", Stdout: "noise\n\"hello\"\n"}, want: "hello"},
		{
			name: "unavailable",
			rule: ytdlptest.Rule{
				Match: "", Exit: 1,
				Stderr: "WARNING: [youtube] fallback\nERROR: [youtube] abcdefghijk: Video unavailable. " +
					"See https://rr1---sn-x.googlevideo.com/videoplayback?sig=SECRET for more\n",
			},
			message: "[youtube] abcdefghijk: Video unavailable. See https://rr1---sn-x.googlevideo.com for more",
			kind:    refusal.ErrUnavailable,
		},
		{
			name:    "bot check",
			rule:    ytdlptest.Rule{Match: "", Exit: 1, Stderr: "ERROR: [youtube] abc: Sign in to confirm you're not a bot\n"},
			message: "[youtube] abc: Sign in to confirm you're not a bot",
			kind:    refusal.ErrSignIn,
		},
		{
			name:    "no error line",
			rule:    ytdlptest.Rule{Match: "", Exit: 2, Stderr: "Usage: yt-dlp [OPTIONS] URL\n\x1b[0;31mbad option\x1b[0m\n"},
			message: "[0;31mbad option[0m",
			kind:    ytdlp.ErrFailed,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			yt := ytdlptest.New(t, tc.rule)

			var out string

			err := yt.Runner().Read(t.Context(), []string{"--flag", "--", "https://youtu.be/x"}, &out)
			if tc.message == "" {
				require.NoError(t, err)
				assert.Equal(t, tc.want, out)
				assert.Equal(t, [][]string{{"--flag", "--", "https://youtu.be/x"}}, yt.Runs(t))

				return
			}

			require.EqualError(t, err, "yt-dlp: "+tc.message)
			assert.NotContains(t, err.Error(), "SECRET")

			require.ErrorIs(t, err, tc.kind)
		})
	}
}

// TestRunnerLimits covers a run that prints more than gofi reads and one still running when its
// context ends, which is killed and reports the context's end.
func TestRunnerLimits(t *testing.T) {
	t.Parallel()

	t.Run("too much output", func(t *testing.T) {
		t.Parallel()

		yt := ytdlptest.New(t, ytdlptest.Rule{Match: "", Flood: ytdlp.OutputLimit + 1})

		err := yt.Runner().Read(t.Context(), []string{"--"}, nil)
		require.EqualError(t, err, "yt-dlp printed more than gofi reads")
	})

	t.Run("context ends", func(t *testing.T) {
		t.Parallel()

		yt := ytdlptest.New(t, ytdlptest.Rule{Match: "", Sleep: "1m"})

		ctx, cancel := context.WithTimeout(t.Context(), 200*time.Millisecond)
		defer cancel()

		start := time.Now()
		err := yt.Runner().Read(ctx, []string{"--"}, nil)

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

	_, err = ytdlptest.Idle().Version(t.Context())
	require.ErrorIs(t, err, ytdlp.ErrFailed)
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

// TestPipe covers the download yt-dlp writes to its output, which reads whole and ends with a bare
// io.EOF. A failed download ends with yt-dlp's error, and closing one that still runs kills it.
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

		require.EqualError(t, err, "yt-dlp: HTTP Error 403: Forbidden")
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

		runner := ytdlptest.Idle()

		_, err := runner.Pipe(t.Context(), []string{"--"}, nil)
		require.ErrorIs(t, err, ytdlp.ErrFailed)
		require.ErrorIs(t, runner.Probe(t.Context()).Failure, ytdlp.ErrFailed)
	})
}

// TestPipeHealth covers what a download says of yt-dlp. A download that crashed counts against it, and one
// that finished clears that. One that gofi closed before its end says nothing.
func TestPipeHealth(t *testing.T) {
	t.Parallel()

	yt := ytdlptest.New(t,
		ytdlptest.Rule{Match: "crash", Exit: 1, Stderr: "Traceback (most recent call last):\nTypeError: bad\n"},
		ytdlptest.Rule{Match: "hang", Sleep: "1m"}, ytdlptest.Rule{Match: "", Stdout: "audio"},
	)
	runner := yt.Runner()

	play := func(args ...string) error {
		body, err := runner.Pipe(t.Context(), args, nil)
		require.NoError(t, err)

		_, err = io.ReadAll(body)
		require.NoError(t, body.Close())

		return err
	}

	require.ErrorIs(t, play("crash"), ytdlp.ErrFailed)
	require.ErrorIs(t, runner.Probe(t.Context()).Failure, ytdlp.ErrFailed)

	hung, err := runner.Pipe(t.Context(), []string{"hang"}, nil)
	require.NoError(t, err)
	require.NoError(t, hung.Close())
	require.ErrorIs(t, runner.Probe(t.Context()).Failure, ytdlp.ErrFailed)

	require.NoError(t, play("play"))
	require.NoError(t, runner.Probe(t.Context()).Failure)
}

// TestCanceledHealth covers runs that a caller gave up before they started. They say nothing of yt-dlp, which
// stays proved.
func TestCanceledHealth(t *testing.T) {
	t.Parallel()

	runner := ytdlptest.New(t, probeRules("2026.08.19")...).Runner()
	runner.Proved()

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	require.ErrorIs(t, runner.Read(ctx, pipeArgs, new(string)), context.Canceled)

	_, err := runner.Pipe(ctx, pipeArgs, nil)
	require.ErrorIs(t, err, context.Canceled)

	health := runner.Probe(t.Context())
	require.NoError(t, health.Failure)
	assert.True(t, health.Proved)
}

// probeRules returns the answers of a computer with yt-dlp of a version and four JavaScript runtimes, of
// which Node is too old and Bun too new.
//
// Parameters:
//   - version: yt-dlp's version.
//
// Returns:
//   - []ytdlptest.Rule: the answers.
func probeRules(version string) []ytdlptest.Rule {
	return []ytdlptest.Rule{
		{Match: "as=yt-dlp --version", Stdout: version + "\n"},
		{
			Match: "as=yt-dlp --ignore-config --no-plugin-dirs --verbose", Exit: 2,
			Stderr: "[debug] yt-dlp version stable@" + version + "\n" +
				"[debug] Optional libraries: Cryptodome-3.23.0, certifi-2026.07.22, yt_dlp_ejs-0.8.0\n" +
				"yt-dlp: error: You must provide at least one URL.\n",
		},
		{Match: "as=deno --version", Stdout: "deno 2.9.7 (stable, release, x86_64-unknown-linux-gnu)\nv8 15.0\n"},
		{Match: "as=node --version", Stdout: "v20.11.0\n"},
		{Match: "as=bun --version", Stdout: "1.4.2\n"},
		{Match: "--crash", Exit: 1},
		{Match: "", Stdout: "{}\n"},
	}
}

// TestProbe covers finding yt-dlp's version. It finds each runtime on the PATH in yt-dlp's order with its
// version, except QuickJS, which is found but not run.
func TestProbe(t *testing.T) {
	t.Parallel()

	yt := ytdlptest.New(t, probeRules("2026.08.19")...)

	found := yt.RunnerWith("yt-dlp", "deno", "node", "qjs", "bun").Probe(t.Context())

	require.NoError(t, found.Ytdlp.Err)
	assert.Equal(t, toolchain.Tool{Err: nil, Path: "/fake/yt-dlp", Version: "2026.08.19"}, found.Ytdlp)
	require.NoError(t, found.Failure)
	assert.False(t, found.Proved)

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
	assert.Len(t, yt.Runs(t), 4, "yt-dlp and three runtimes once each, QuickJS never")
}

// TestProbeHealth covers how yt-dlp is doing after gofi's own runs. A crash counts until a run works, and a
// source's Test that played a video counts until a crash.
func TestProbeHealth(t *testing.T) {
	t.Parallel()

	runner := ytdlptest.New(t, probeRules("2099.01.01")...).RunnerWith("yt-dlp", "deno")
	health := func() toolchain.Health { return new(runner.Probe(t.Context())).Health() }

	assert.Equal(t, toolchain.Found, health())

	runner.Proved()
	assert.Equal(t, toolchain.Proved, health())

	require.ErrorIs(t, runner.Read(t.Context(), []string{"--crash"}, nil), ytdlp.ErrFailed)
	assert.Equal(t, toolchain.Failed, health())

	require.NoError(t, runner.Read(t.Context(), []string{"--"}, new(struct{})))
	assert.Equal(t, toolchain.Found, health())

	old := ytdlptest.New(t, probeRules("2020.01.01")...).RunnerWith("yt-dlp", "deno")
	assert.Equal(t, toolchain.Outdated, new(old.Probe(t.Context())).Health())
}

// TestEJS covers the version of yt-dlp-ejs, which yt-dlp's debug header lists. A yt-dlp without it, and a
// computer without yt-dlp, give none.
func TestEJS(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "0.8.0", ytdlptest.New(t, probeRules("2026.08.19")...).Runner().EJS(t.Context()))
	assert.Empty(t, ytdlptest.New(t, ytdlptest.Rule{Match: "", Exit: 2}).Runner().EJS(t.Context()))
	assert.Empty(t, ytdlptest.Missing().EJS(t.Context()))
}

// TestProbeMissing covers a PATH without yt-dlp or any runtime, a runtime whose version output is not one
// gofi reads, and a runtime that fails, whose error names it alone.
func TestProbeMissing(t *testing.T) {
	t.Parallel()

	found := ytdlptest.Missing().Probe(t.Context())

	require.ErrorIs(t, found.Ytdlp.Err, toolchain.ErrNoYtdlp)
	assert.Empty(t, found.Runtimes)
	assert.Equal(t, toolchain.Missing, found.Health())

	yt := ytdlptest.New(t, ytdlptest.Rule{Match: "as=yt-dlp --version", Stdout: "2026.08.19\n"},
		ytdlptest.Rule{Match: "as=deno", Exit: 3}, ytdlptest.Rule{Match: "as=node", Stdout: "node, version unknown\n"})

	found = yt.RunnerWith("yt-dlp", "deno", "node").Probe(t.Context())

	require.Len(t, found.Runtimes, 2)
	require.EqualError(t, found.Runtimes[0].Err, "run /fake/deno --version: exit status 3")
	require.ErrorIs(t, found.Runtimes[1].Err, ytdlp.ErrNoVersion)
	assert.Equal(t, toolchain.NoRuntime, found.Health())
}
