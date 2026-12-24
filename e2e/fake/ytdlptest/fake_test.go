// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package ytdlptest

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/source/youtube/ytdlp/toolchain"
)

// TestMain runs the test binary as the fake yt-dlp when a test's runner starts it as one, and runs
// the tests otherwise.
func TestMain(m *testing.M) {
	if code, faking := AnswerRun(); faking {
		os.Exit(code)
	}

	os.Exit(m.Run())
}

// TestFake covers a run through the fake's runner. The first rule its arguments match gives the
// output, with the run's number in place of {{n}} and a file printed after. The fake records each
// run's arguments and the info a run read on its input.
func TestFake(t *testing.T) {
	t.Parallel()

	printed := filepath.Join(t.TempDir(), "printed")
	require.NoError(t, os.WriteFile(printed, []byte(` and the file"`), 0o600))

	yt := New(t,
		Rule{Match: "--version", Stdout: "2026.08.19"},
		Rule{Match: "", Stdout: `"run {{n}}`, Cat: printed},
	)

	assert.Nil(t, yt.Runs(t), "no run yet")
	assert.Empty(t, yt.Input(t), "no input yet")

	version, err := yt.Runner().Version(t.Context())
	require.NoError(t, err)
	assert.Equal(t, "2026.08.19", version)

	var out string

	args := []string{"--", "https://www.youtube.com/watch?v=abcdefghijk"}
	require.NoError(t, yt.Runner().Read(t.Context(), args, &out))
	assert.Equal(t, "run 2 and the file", out)

	body, err := yt.Runner().Pipe(t.Context(), []string{"--load-info-json", "-"}, []byte(`{"id":"x"}`))
	require.NoError(t, err)

	piped, err := io.ReadAll(body)
	require.NoError(t, err)
	assert.Equal(t, `"run 3 and the file"`, string(piped))
	require.NoError(t, body.Close())

	runs := yt.Runs(t)
	require.Len(t, runs, 3)
	assert.Equal(t, args, runs[1])
	assert.JSONEq(t, `{"id":"x"}`, yt.Input(t))
}

// TestRunners covers the programs each runner finds. That is yt-dlp alone, the ones a test names, or
// none.
func TestRunners(t *testing.T) {
	t.Parallel()

	yt := New(t, Rule{Match: "as=yt-dlp", Stdout: "2026.08.19"}, Rule{Match: "as=deno", Stdout: "deno 2.9.7"})

	alone := yt.Runner().Probe(t.Context())
	assert.Equal(t, "/fake/yt-dlp", alone.Ytdlp.Path)
	assert.Empty(t, alone.Runtimes)

	with := yt.RunnerWith("yt-dlp", "deno").Probe(t.Context())
	require.Len(t, with.Runtimes, 1)
	assert.Equal(t, "2.9.7", with.Runtimes[0].Version)

	none := Missing().Probe(t.Context())
	require.ErrorIs(t, none.Ytdlp.Err, toolchain.ErrNoYtdlp)
	assert.Empty(t, none.Runtimes)
}

// TestFakeCommand covers the process factory replacing each program under the name it is run by.
// A probe of yt-dlp and a probe of a runtime then get different answers.
func TestFakeCommand(t *testing.T) {
	t.Parallel()

	yt := New(t, Rule{Match: "as=node", Stdout: "v22.1.0"}, Rule{Match: "as=yt-dlp", Exit: 2})

	out, err := yt.command()(t.Context(), "/usr/bin/node", "--version").Output()
	require.NoError(t, err)
	assert.Equal(t, "v22.1.0", string(out))

	err = yt.command()(t.Context(), "/usr/bin/yt-dlp", "--version").Run()
	require.Error(t, err)
}

// TestFakeCommandCoverage covers each process getting a coverage folder of its own, which exists.
func TestFakeCommandCoverage(t *testing.T) {
	t.Parallel()

	command := New(t).command()
	folders := map[string]bool{}

	for range 3 {
		// The last value of a variable is the one a process gets.
		env := command(t.Context(), "yt-dlp").Env
		folder, found := strings.CutPrefix(env[len(env)-1], coverDirEnv+"=")

		require.True(t, found)
		assert.DirExists(t, folder)

		folders[folder] = true
	}

	assert.Len(t, folders, 3)
}
