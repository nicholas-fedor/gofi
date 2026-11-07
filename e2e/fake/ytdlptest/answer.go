// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package ytdlptest

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Exit statuses of a run the fake cannot answer.
const (
	// exitNoRule is the status of a run no rule matches.
	exitNoRule = 2
	// exitBroken is the status of a run the fake cannot read its setup for, or cannot record or
	// answer.
	exitBroken = 3
)

// AnswerRun answers one run as the fake yt-dlp when a [Fake]'s runner started the test binary as
// one, and does nothing otherwise. A package whose tests use a Fake calls it first in its
// TestMain:
//
//	func TestMain(m *testing.M) {
//		if code, faking := ytdlptest.AnswerRun(); faking {
//			os.Exit(code)
//		}
//
//		os.Exit(m.Run())
//	}
//
// Returns:
//   - int: the run's exit status.
//   - bool: whether the binary ran as the fake.
func AnswerRun() (int, bool) {
	path := os.Getenv(fakeEnv)
	if path == "" {
		return 0, false
	}

	return run(path, os.Getenv(fakeAsEnv), os.Args[1:]), true
}

// run answers one run as the fake, by the first rule that matches its arguments.
//
// Parameters:
//   - path: the setup file.
//   - as: the program the fake stands in for.
//   - args: the run's arguments.
//
// Returns:
//   - int: the exit status.
func run(path, as string, args []string) int {
	data, err := os.ReadFile(path) //nolint:gosec // The path is the setup file the test's own fake wrote.
	if err != nil {
		return exitBroken
	}

	var fake setup

	err = json.Unmarshal(data, &fake)
	if err != nil {
		return exitBroken
	}

	number, err := record(&fake, args)
	if err != nil {
		return exitBroken
	}

	joined := "as=" + as + " " + strings.Join(args, " ")

	for i := range fake.Rules {
		if strings.Contains(joined, fake.Rules[i].Match) {
			return answer(&fake.Rules[i], number)
		}
	}

	_, _ = fmt.Fprintln(os.Stderr, "ERROR: the fake has no answer for", joined)

	return exitNoRule
}

// record logs a run's arguments and keeps the info a run reads on its input. It also counts the
// run.
//
// Parameters:
//   - fake: the setup.
//   - args: the run's arguments.
//
// Returns:
//   - int: the run's number, counting from 1.
//   - error: the failure to write a record.
func record(fake *setup, args []string) (int, error) {
	err := recordRun(fake.Log, args)
	if err != nil {
		return 0, err
	}

	if fake.Input != "" && slices.Contains(args, "--load-info-json") {
		read, err := io.ReadAll(os.Stdin)
		if err != nil {
			return 0, fmt.Errorf("read the input: %w", err)
		}

		err = os.WriteFile(fake.Input, read, filePerm)
		if err != nil {
			return 0, fmt.Errorf("keep the input: %w", err)
		}
	}

	return countRun(fake.Count)
}

// answer waits as a rule says, prints what it says, and returns its exit status.
//
// Parameters:
//   - rule: the rule.
//   - number: the run's number.
//
// Returns:
//   - int: the rule's exit status, or 3 when the fake cannot answer.
func answer(rule *Rule, number int) int {
	if rule.Sleep != "" {
		wait, err := time.ParseDuration(rule.Sleep)
		if err != nil {
			return exitBroken
		}

		time.Sleep(wait)
	}

	err := respond(rule, number)
	if err != nil {
		return exitBroken
	}

	return rule.Exit
}

// respond writes what a rule says: its output, the file it names, its filler and its errors.
//
// Parameters:
//   - rule: the rule.
//   - number: the run's number, for {{n}} in the output.
//
// Returns:
//   - error: the failure to read the file or to write.
func respond(rule *Rule, number int) error {
	_, err := os.Stdout.WriteString(strings.ReplaceAll(rule.Stdout, "{{n}}", strconv.Itoa(number)))
	if err != nil {
		return fmt.Errorf("print the output: %w", err)
	}

	if rule.Cat != "" {
		err = cat(rule.Cat)
		if err != nil {
			return err
		}
	}

	if rule.Flood > 0 {
		_, err = os.Stdout.Write(make([]byte, rule.Flood))
		if err != nil {
			return fmt.Errorf("print the filler: %w", err)
		}
	}

	_, err = os.Stderr.WriteString(rule.Stderr)
	if err != nil {
		return fmt.Errorf("print the errors: %w", err)
	}

	return nil
}

// cat prints a file.
//
// Parameters:
//   - path: the file.
//
// Returns:
//   - error: the failure to open or print it.
func cat(path string) error {
	file, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("open the file to print: %w", err)
	}

	defer func() { _ = file.Close() }()

	_, err = io.Copy(os.Stdout, file)
	if err != nil {
		return fmt.Errorf("print the file: %w", err)
	}

	return nil
}

// recordRun appends a run's arguments to the log.
//
// Parameters:
//   - path: the log, or "" to keep none.
//   - args: the arguments.
//
// Returns:
//   - error: the failure to write the log.
func recordRun(path string, args []string) error {
	if path == "" {
		return nil
	}

	line, _ := json.Marshal(args)

	file, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, filePerm)
	if err != nil {
		return fmt.Errorf("open the run log: %w", err)
	}

	_, err = file.Write(append(line, '\n'))

	return errors.Join(err, file.Close())
}

// countRun counts a run, for the tests whose runs answer differently one after another.
//
// Parameters:
//   - path: the counter file, or "" to count none.
//
// Returns:
//   - int: the run's number, counting from 1.
//   - error: the failure to read or write the counter.
func countRun(path string) (int, error) {
	if path == "" {
		return 1, nil
	}

	data, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return 0, fmt.Errorf("read the run count: %w", err)
	}

	number := 1

	if len(data) > 0 {
		last, convErr := strconv.Atoi(strings.TrimSpace(string(data)))
		if convErr != nil {
			return 0, fmt.Errorf("read the run count: %w", convErr)
		}

		number = last + 1
	}

	err = os.WriteFile(path, []byte(strconv.Itoa(number)), filePerm)
	if err != nil {
		return 0, fmt.Errorf("write the run count: %w", err)
	}

	return number, nil
}
