// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package ytdlptest

import (
	"bufio"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/sources/youtube/ytdlp"
)

// Rule is one answer of the fake yt-dlp: the first rule whose Match the run's arguments
// hold answers it.
type Rule struct {
	// Match is a text the arguments, after "as=<program> ", must hold, or "" for any run.
	Match string `json:"match"`
	// Stdout is printed first, with {{n}} replaced by the run's number, counting from 1.
	Stdout string `json:"stdout"`
	// Cat names a file printed after Stdout.
	Cat string `json:"cat"`
	// Stderr is written to the error stream.
	Stderr string `json:"stderr"`
	// Sleep is how long to wait before answering, such as 1m for a run that hangs.
	Sleep string `json:"sleep"`
	// Exit is the exit status.
	Exit int `json:"exit"`
	// Flood is how many filler bytes to print after the rest.
	Flood int `json:"flood"`
}

// setup is what a fake yt-dlp answers, and where it records its runs.
type setup struct {
	// Log is the file each run appends its arguments to, as a JSON array on a line.
	Log string `json:"log"`
	// Count is the file that counts the runs.
	Count string `json:"count"`
	// Input is the file a run that reads info on its input writes what it read to.
	Input string `json:"input"`
	// Rules are the answers.
	Rules []Rule `json:"rules"`
}

// Fake is a fake yt-dlp a test sets up.
type Fake struct {
	// path is its configuration file.
	path string
	// setup is its configuration.
	setup setup
}

// filePerm is the mode of the files the fake writes, which only the test's user reads.
const filePerm = 0o600

// The environment that turns the test binary into the fake yt-dlp, which [AnswerRun] reads.
const (
	// fakeEnv names the fake's configuration file.
	fakeEnv = "GOFI_FAKE_YTDLP"
	// fakeAsEnv names the program the fake stands in for, such as yt-dlp or deno.
	fakeAsEnv = "GOFI_FAKE_AS"
)

// New sets up a fake yt-dlp with rules, in a directory of the test's own.
//
// Parameters:
//   - t: the test.
//   - rules: the answers, the first match first.
//
// Returns:
//   - *Fake: the fake.
func New(t *testing.T, rules ...Rule) *Fake {
	t.Helper()

	dir := t.TempDir()
	fake := setup{
		Rules: rules, Log: filepath.Join(dir, "runs.log"), Count: filepath.Join(dir, "count"),
		Input: filepath.Join(dir, "input"),
	}

	data, _ := json.Marshal(fake)

	path := filepath.Join(dir, "fake.json")
	require.NoError(t, os.WriteFile(path, data, filePerm))

	return &Fake{path: path, setup: fake}
}

// Command returns the factory of the fake's processes, for code that takes one in place of a
// runner, such as a probe of the tools on PATH.
//
// Returns:
//   - ytdlp.CommandFunc: the factory.
func (f *Fake) Command() ytdlp.CommandFunc {
	return command(f.path)
}

// Input returns what the last run that read info on its input read.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - string: the input, or "" when no run read any.
func (f *Fake) Input(t *testing.T) string {
	t.Helper()

	data, err := os.ReadFile(f.setup.Input)
	if os.IsNotExist(err) {
		return ""
	}

	require.NoError(t, err)

	return string(data)
}

// Runner returns a runner of the fake.
//
// Returns:
//   - *ytdlp.Runner: the runner, whose processes run the test binary as the fake.
func (f *Fake) Runner() *ytdlp.Runner {
	return ytdlp.NewRunner("/fake/yt-dlp", command(f.path))
}

// Runs returns the arguments of every run so far, in order.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - [][]string: the arguments of each run.
func (f *Fake) Runs(t *testing.T) [][]string {
	t.Helper()

	file, err := os.Open(f.setup.Log)
	if os.IsNotExist(err) {
		return nil
	}

	require.NoError(t, err)

	defer func() { _ = file.Close() }()

	var runs [][]string

	lines := bufio.NewScanner(file)
	for lines.Scan() {
		var args []string

		require.NoError(t, json.Unmarshal(lines.Bytes(), &args))

		runs = append(runs, args)
	}

	return runs
}

// command returns a command factory that runs the test binary as a fake of each program,
// configured by the setup file at path.
//
// Parameters:
//   - path: the fake's setup file.
//
// Returns:
//   - ytdlp.CommandFunc: the factory.
func command(path string) ytdlp.CommandFunc {
	return func(ctx context.Context, name string, args ...string) *exec.Cmd {
		//nolint:gosec // The fake runs the test binary itself, with arguments the test's own code built.
		cmd := exec.CommandContext(ctx, os.Args[0], args...)

		cmd.Env = append(os.Environ(), fakeEnv+"="+path, fakeAsEnv+"="+filepath.Base(name))

		return cmd
	}
}
