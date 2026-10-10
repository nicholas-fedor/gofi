// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

import (
	"context"
	"errors"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestRunnerOutput covers a run's output: what yt-dlp prints comes back whole, the arguments
// reach it as given, and a failed run gives a RunError with yt-dlp's last error line, its links
// cut to their hosts, and the kind of failure it names.
func TestRunnerOutput(t *testing.T) {
	t.Parallel()

	// cases lists a fake's answer with what the run gives.
	cases := []struct {
		name    string
		rule    fakeRule
		want    string
		message string
		kind    error
	}{
		{name: "printed", rule: fakeRule{Match: "", Stdout: "hello\n"}, want: "hello\n"},
		{
			name: "unavailable",
			rule: fakeRule{
				Match: "", Exit: 1,
				Stderr: "WARNING: [youtube] fallback\nERROR: [youtube] abcdefghijk: Video unavailable. " +
					"See https://rr1---sn-x.googlevideo.com/videoplayback?sig=SECRET for more\n",
			},
			message: "[youtube] abcdefghijk: Video unavailable. See https://rr1---sn-x.googlevideo.com for more",
			kind:    ErrUnavailable,
		},
		{
			name:    "bot check",
			rule:    fakeRule{Match: "", Exit: 1, Stderr: "ERROR: [youtube] abc: Sign in to confirm you're not a bot\n"},
			message: "[youtube] abc: Sign in to confirm you're not a bot",
			kind:    ErrSignIn,
		},
		{
			name:    "no error line",
			rule:    fakeRule{Match: "", Exit: 2, Stderr: "Usage: yt-dlp [OPTIONS] URL\n\x1b[0;31mbad option\x1b[0m\n"},
			message: "[0;31mbad option[0m",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			yt := newFake(t, tc.rule)

			out, err := yt.runner().output(t.Context(), []string{"--flag", "--", "https://youtu.be/x"})
			if tc.message == "" {
				require.NoError(t, err)
				assert.Equal(t, tc.want, string(out))
				assert.Equal(t, [][]string{{"--flag", "--", "https://youtu.be/x"}}, yt.runs(t))

				return
			}

			runErr, ok := errors.AsType[*RunError](err)
			require.True(t, ok, "a RunError: %v", err)
			assert.Equal(t, tc.message, runErr.Message)
			assert.NotContains(t, err.Error(), "SECRET")

			if tc.kind != nil {
				require.ErrorIs(t, err, tc.kind)
			} else {
				require.NotErrorIs(t, err, ErrUnavailable)
				require.NotErrorIs(t, err, ErrSignIn)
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

		yt := newFake(t, fakeRule{Match: "", Flood: outputLimit + 1})

		_, err := yt.runner().output(t.Context(), []string{"--"})
		require.ErrorIs(t, err, ErrOutputTooLarge)
	})

	t.Run("context ends", func(t *testing.T) {
		t.Parallel()

		yt := newFake(t, fakeRule{Match: "", Sleep: "1m"})

		ctx, cancel := context.WithTimeout(t.Context(), 200*time.Millisecond)
		defer cancel()

		start := time.Now()
		_, err := yt.runner().output(ctx, []string{"--"})

		require.ErrorIs(t, err, context.DeadlineExceeded)
		assert.Less(t, time.Since(start), 10*time.Second, "the run was killed")
	})
}

// TestRunnerVersion covers asking yt-dlp for its version, and describing a failed start.
func TestRunnerVersion(t *testing.T) {
	t.Parallel()

	yt := newFake(t, fakeRule{Match: "--version", Stdout: "2026.08.19\n"})

	version, err := yt.runner().Version(t.Context())
	require.NoError(t, err)
	assert.Equal(t, "2026.08.19", version)
	assert.Equal(t, "/fake/yt-dlp", yt.runner().Path())

	missing := newRunner("/no/such/yt-dlp", exec.CommandContext)

	_, err = missing.Version(t.Context())
	require.Error(t, err)
}

// TestFindRunnerMissing covers looking for yt-dlp on a PATH without it.
func TestFindRunnerMissing(t *testing.T) {
	t.Setenv("PATH", t.TempDir())

	_, err := FindRunner()
	require.ErrorIs(t, err, ErrNoYtdlp)
}

// TestRunError covers how a failed run reads, with and without a message from yt-dlp.
func TestRunError(t *testing.T) {
	t.Parallel()

	ended := errors.New("exit status 1")

	assert.Equal(t, "yt-dlp: exit status 1", (&RunError{Err: ended, kind: nil, Message: ""}).Error())
	assert.Equal(t, "yt-dlp: gone", (&RunError{Err: ended, kind: nil, Message: "gone"}).Error())
	require.ErrorIs(t, &RunError{Err: ended, kind: nil, Message: ""}, ended)
}

// TestLastError covers picking yt-dlp's message: the last error line wins, a long one is cut,
// and nothing written gives nothing.
func TestLastError(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "second", lastError("ERROR: first\nnoise\nERROR: second\nmore noise\n"))
	assert.Empty(t, lastError(""))

	long := lastError("ERROR: " + strings.Repeat("é", messageLimit+10))
	assert.Len(t, []rune(long), messageLimit+1)
	assert.True(t, strings.HasSuffix(long, "…"))
}

// TestTailBuffer covers keeping only the end of a long error stream.
func TestTailBuffer(t *testing.T) {
	t.Parallel()

	buf := &tailBuffer{data: nil, limit: 4}

	_, _ = buf.Write([]byte("abc"))
	_, _ = buf.Write([]byte("def"))

	assert.Equal(t, "cdef", buf.String())
}
