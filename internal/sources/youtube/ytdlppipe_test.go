// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

import (
	"errors"
	"io"
	"os/exec"
	"testing"
	"testing/iotest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestPipe covers the download yt-dlp writes to its output: it reads whole and ends with a bare
// io.EOF, a failed download ends with yt-dlp's error, and closing a download that still runs
// kills it.
func TestPipe(t *testing.T) {
	t.Parallel()

	t.Run("whole", func(t *testing.T) {
		t.Parallel()

		data := audioFixture(t, "dash.webm")
		yt := newFake(t, fakeRule{Match: "--output -", Cat: audioFixturePath(t, "dash.webm")})

		body, err := yt.runner().pipe(t.Context(), runArgs{cookies: nil}.pipe(Home+"/watch?v=abcdefghijk", "251"), nil)
		require.NoError(t, err)

		require.NoError(t, iotest.TestReader(body, data))
		require.NoError(t, body.Close())
	})

	t.Run("failed", func(t *testing.T) {
		t.Parallel()

		yt := newFake(t, fakeRule{Match: "", Stdout: "part", Exit: 1, Stderr: "ERROR: HTTP Error 403: Forbidden\n"})

		body, err := yt.runner().pipe(t.Context(), runArgs{cookies: nil}.pipe(Home+"/watch?v=abcdefghijk", "251"), nil)
		require.NoError(t, err)

		data, err := io.ReadAll(body)
		assert.Equal(t, "part", string(data))

		runErr, ok := errors.AsType[*RunError](err)
		require.True(t, ok, "a RunError: %v", err)
		assert.Equal(t, "HTTP Error 403: Forbidden", runErr.Message)
		require.NoError(t, body.Close())
	})

	t.Run("closed while running", func(t *testing.T) {
		t.Parallel()

		yt := newFake(t, fakeRule{Match: "", Sleep: "1m"})

		body, err := yt.runner().pipe(t.Context(), runArgs{cookies: nil}.pipe(Home+"/watch?v=abcdefghijk", "251"), nil)
		require.NoError(t, err)

		start := time.Now()

		require.NoError(t, body.Close())
		assert.Less(t, time.Since(start), 10*time.Second, "closing killed yt-dlp")
	})

	t.Run("input", func(t *testing.T) {
		t.Parallel()

		data := audioFixture(t, "dash.webm")
		yt := newFake(t, fakeRule{Match: "--load-info-json -", Cat: audioFixturePath(t, "dash.webm")})

		body, err := yt.runner().pipe(t.Context(), runArgs{cookies: nil}.pipeInfo("251"), []byte(`{"id":"x"}`))
		require.NoError(t, err)

		require.NoError(t, iotest.TestReader(body, data))
		require.NoError(t, body.Close())
		assert.JSONEq(t, `{"id":"x"}`, yt.input(t), "yt-dlp read the info on its input")
	})

	t.Run("no program", func(t *testing.T) {
		t.Parallel()

		_, err := newRunner("/no/such/yt-dlp", exec.CommandContext).pipe(t.Context(), []string{"--"}, nil)
		require.Error(t, err)
	})
}
