// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// fakeRule is one answer of the fake yt-dlp: the first rule whose Match the run's arguments
// hold answers it.
type fakeRule struct {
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

// fakeConfig is what a fake yt-dlp answers, and where it records its runs.
type fakeConfig struct {
	// Rules are the answers.
	Rules []fakeRule `json:"rules"`
	// Log is the file each run appends its arguments to, as a JSON array on a line.
	Log string `json:"log"`
	// Count is the file that counts the runs.
	Count string `json:"count"`
	// Input is the file a run that reads info on its input writes what it read to.
	Input string `json:"input"`
}

// fake is a fake yt-dlp a test sets up.
type fake struct {
	// path is its configuration file.
	path string
	// config is its configuration.
	config fakeConfig
}

// The environment that turns the test binary into the fake yt-dlp.
const (
	// fakeEnv names the fake's configuration file.
	fakeEnv = "GOFI_FAKE_YTDLP"
	// fakeAsEnv names the program the fake stands in for, such as yt-dlp or deno.
	fakeAsEnv = "GOFI_FAKE_AS"
)

// newFake sets up a fake yt-dlp with rules, in a directory of the test's own.
//
// Parameters:
//   - t: the test.
//   - rules: the answers, the first match first.
//
// Returns:
//   - *fake: the fake.
func newFake(t *testing.T, rules ...fakeRule) *fake {
	t.Helper()

	dir := t.TempDir()
	config := fakeConfig{
		Rules: rules, Log: filepath.Join(dir, "runs.log"), Count: filepath.Join(dir, "count"),
		Input: filepath.Join(dir, "input"),
	}

	data, _ := json.Marshal(config)

	path := filepath.Join(dir, "fake.json")
	require.NoError(t, os.WriteFile(path, data, 0o600))

	return &fake{path: path, config: config}
}

// runner returns a runner of the fake.
//
// Returns:
//   - *Runner: the runner, whose processes run the test binary as the fake.
func (f *fake) runner() *Runner {
	return newRunner("/fake/yt-dlp", fakeCommand(f.path))
}

// runs returns the arguments of every run so far, in order.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - [][]string: the arguments of each run.
func (f *fake) runs(t *testing.T) [][]string {
	t.Helper()

	file, err := os.Open(f.config.Log)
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

// input returns what the last run that read info on its input read.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - string: the input, or "" when no run read any.
func (f *fake) input(t *testing.T) string {
	t.Helper()

	data, err := os.ReadFile(f.config.Input)
	if os.IsNotExist(err) {
		return ""
	}

	require.NoError(t, err)

	return string(data)
}

// fakeCommand returns a command factory that runs the test binary as a fake of each program,
// configured by the file at config.
//
// Parameters:
//   - config: the fake's configuration file.
//
// Returns:
//   - commandFunc: the factory.
func fakeCommand(config string) commandFunc {
	return func(ctx context.Context, name string, args ...string) *exec.Cmd {
		cmd := exec.CommandContext(ctx, os.Args[0], args...)
		cmd.Env = append(os.Environ(), fakeEnv+"="+config, fakeAsEnv+"="+filepath.Base(name))

		return cmd
	}
}

// runFake answers one run as the fake, by the first rule that matches its arguments.
//
// Parameters:
//   - path: the configuration file.
//   - as: the program the fake stands in for.
//   - args: the run's arguments.
//
// Returns:
//   - int: the exit status.
func runFake(path, as string, args []string) int {
	data, err := os.ReadFile(path)
	if err != nil {
		return 3
	}

	var config fakeConfig

	err = json.Unmarshal(data, &config)
	if err != nil {
		return 3
	}

	recordRun(config.Log, args)

	if config.Input != "" && slices.Contains(args, "--load-info-json") {
		read, _ := io.ReadAll(os.Stdin)
		_ = os.WriteFile(config.Input, read, 0o600)
	}

	run := countRun(config.Count)
	joined := "as=" + as + " " + strings.Join(args, " ")

	for _, rule := range config.Rules {
		if strings.Contains(joined, rule.Match) {
			return answer(&rule, run)
		}
	}

	_, _ = fmt.Fprintln(os.Stderr, "ERROR: the fake has no answer for", joined)

	return 2
}

// answer prints what a rule says, and returns its exit status.
//
// Parameters:
//   - rule: the rule.
//   - run: the run's number.
//
// Returns:
//   - int: the exit status.
func answer(rule *fakeRule, run int) int {
	if rule.Sleep != "" {
		wait, err := time.ParseDuration(rule.Sleep)
		if err == nil {
			time.Sleep(wait)
		}
	}

	_, _ = os.Stdout.WriteString(strings.ReplaceAll(rule.Stdout, "{{n}}", strconv.Itoa(run)))

	if rule.Cat != "" {
		file, err := os.Open(rule.Cat)
		if err == nil {
			_, _ = io.Copy(os.Stdout, file)
			_ = file.Close()
		}
	}

	if rule.Flood > 0 {
		_, _ = os.Stdout.Write(make([]byte, rule.Flood))
	}

	_, _ = os.Stderr.WriteString(rule.Stderr)

	return rule.Exit
}

// recordRun appends a run's arguments to the log.
//
// Parameters:
//   - path: the log, or "".
//   - args: the arguments.
func recordRun(path string, args []string) {
	if path == "" {
		return
	}

	line, _ := json.Marshal(args)

	file, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}

	_, _ = file.Write(append(line, '\n'))
	_ = file.Close()
}

// countRun counts a run, for the tests whose runs answer differently one after another.
//
// Parameters:
//   - path: the counter file, or "".
//
// Returns:
//   - int: the run's number, counting from 1.
func countRun(path string) int {
	if path == "" {
		return 1
	}

	data, _ := os.ReadFile(path)
	run, _ := strconv.Atoi(strings.TrimSpace(string(data)))
	run++

	_ = os.WriteFile(path, []byte(strconv.Itoa(run)), 0o600)

	return run
}
