// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e

// Command tuidrive runs gofi in a sandboxed pseudo-terminal and drives it with commands read one
// per line, printing the screen as text after each one.
//
//	go run -tags e2e ./tools/tuidrive [flags] < commands
//
// The commands are:
//
//	keys NAME...       press keys by name, such as keys / down enter
//	type TEXT          type the rest of the line
//	click X Y          click the left button at a cell, counted from 0
//	dclick X Y         double-click a cell
//	wheel up|down X Y  turn the wheel a step over a cell
//	resize W H         resize the terminal
//	screen             print the screen
//	wait TEXT [DUR]    wait up to DUR, such as 5s, for a row to hold TEXT (default 10s)
//	sleep DUR          pause, such as 500ms
//	cell X Y           print the text, colors and attributes of a cell
//	snapshot PATH      write the screen to a file
//	log                print the end of the gofi log
//	quit               quit gofi and report how it exited
//
// Blank lines and lines that start with # are skipped, and the end of the input quits.
package main

import (
	"context"
	"crypto/rand"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"

	"github.com/nicholas-fedor/gofi/e2e/fake/subsonictest"
	"github.com/nicholas-fedor/gofi/e2e/fixture"
	"github.com/nicholas-fedor/gofi/e2e/harness"
	"github.com/nicholas-fedor/gofi/e2e/setup"
)

// config holds the command-line flags.
type config struct {
	// binary is a prebuilt e2e gofi binary, or "" to build one.
	binary string
	// input is a file or FIFO to read commands from, or "" for standard input.
	input string
	// subsonic names a fake Subsonic server to add, or "" for none.
	subsonic string
	// width is the terminal width.
	width int
	// height is the terminal height.
	height int
	// library seeds the default local library.
	library bool
	// keep leaves the sandbox on disk.
	keep bool
}

// passphrasePrefix starts the passphrase that locks the secrets file of the fake Subsonic server's
// credentials, which is new on every run.
const passphrasePrefix = "tuidrive-"

// main runs the driver and exits with its status.
func main() {
	os.Exit(run())
}

// run parses the flags, starts gofi, and drives it.
//
// Returns:
//   - int: 0 when gofi quit cleanly, 1 otherwise, or 2 for bad flags.
func run() int {
	cfg, err := parse(os.Args[1:])
	if err != nil {
		return 2 //nolint:mnd // The flag package exits with 2 for bad flags.
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	err = drive(ctx, &cfg)
	if err != nil {
		_, _ = fmt.Fprintln(os.Stderr, "tuidrive:", err)

		return 1
	}

	return 0
}

// parse reads the flags.
//
// Parameters:
//   - args: the arguments after the program name.
//
// Returns:
//   - config: the flags.
//   - error: the parse failure, which the flag package has reported.
func parse(args []string) (config, error) {
	var cfg config

	flags := flag.NewFlagSet("tuidrive", flag.ContinueOnError)
	flags.IntVar(&cfg.width, "width", 80, "terminal width")    //nolint:mnd // The compact layout's width.
	flags.IntVar(&cfg.height, "height", 24, "terminal height") //nolint:mnd // The compact layout's height.
	flags.BoolVar(&cfg.library, "library", true, "seed the default local library")
	flags.StringVar(&cfg.subsonic, "subsonic", "", "add a fake Subsonic server with this name")
	flags.StringVar(&cfg.input, "in", "", "read commands from this file or FIFO instead of standard input")
	flags.StringVar(&cfg.binary, "binary", "", "use this gofi binary, built with -tags e2e, instead of building one")
	flags.BoolVar(&cfg.keep, "keep", false, "keep the sandbox and print its path")

	err := flags.Parse(args)
	if err != nil {
		return config{}, fmt.Errorf("parse flags: %w", err)
	}

	return cfg, nil
}

// drive builds gofi when needed and drives it in a new sandbox, which it then closes or keeps.
//
// Parameters:
//   - ctx: cancellation for the whole run.
//   - cfg: the flags.
//
// Returns:
//   - error: the build, start, input, or drive failure, or a credential that leaked into the sandbox.
func drive(ctx context.Context, cfg *config) error {
	binary := cfg.binary

	if binary == "" {
		dir, err := os.MkdirTemp("", "tuidrive-")
		if err != nil {
			return fmt.Errorf("create build directory: %w", err)
		}

		defer func() { _ = os.RemoveAll(dir) }()

		binary, err = harness.Build(ctx, dir)
		if err != nil {
			return err //nolint:wrapcheck // Build names what failed.
		}
	}

	in, closeIn, err := input(cfg.input)
	if err != nil {
		return err
	}

	defer closeIn()

	sb, err := harness.NewSandbox(binary, nil)
	if err != nil {
		return err //nolint:wrapcheck // NewSandbox names what failed.
	}

	finish := sb.Close

	if cfg.keep {
		_, _ = fmt.Fprintln(os.Stderr, "tuidrive: sandbox", sb.Root)

		finish = sb.CheckLeaks
	}

	return errors.Join(driveIn(ctx, cfg, sb, in), finish())
}

// driveIn seeds the sandbox with what the flags select, starts gofi in it, and runs the commands.
//
// Parameters:
//   - ctx: cancellation for the whole run.
//   - cfg: the flags.
//   - sb: the sandbox.
//   - in: the commands.
//
// Returns:
//   - error: the seed, start, or drive failure.
func driveIn(ctx context.Context, cfg *config, sb *harness.Sandbox, in io.Reader) error {
	if cfg.library {
		err := setup.SeedLibrary(ctx, sb, fixture.DefaultLibrary())
		if err != nil {
			return err //nolint:wrapcheck // SeedLibrary names what failed.
		}
	}

	passphrase := ""

	if cfg.subsonic != "" {
		server := subsonictest.New(fixture.RemoteLibrary())
		defer server.Close()

		// A passphrase of its own can match no other text in the sandbox, so the leak scan at the
		// end finds only a real leak.
		passphrase = passphrasePrefix + rand.Text()

		err := setup.AddSubsonic(ctx, sb, cfg.subsonic, server, passphrase)
		if err != nil {
			return err //nolint:wrapcheck // AddSubsonic names what failed.
		}
	}

	term, err := harness.Launch(ctx, sb, &harness.Options{
		Setup: nil, Binary: "", Passphrase: passphrase, Args: nil, Env: nil, Width: cfg.width, Height: cfg.height,
	})
	if err != nil {
		return err //nolint:wrapcheck // Launch names what failed.
	}

	return runCommands(ctx, term, in, os.Stdout)
}

// input opens where the commands come from. A FIFO is opened for writing too, which prevents an end
// of input between the writers that send commands to it.
//
// Parameters:
//   - path: the file or FIFO, or "" for standard input.
//
// Returns:
//   - [io.Reader]: the commands.
//   - func(): closes the input.
//   - error: the open failure.
func input(path string) (io.Reader, func(), error) {
	if path == "" {
		return os.Stdin, func() {}, nil
	}

	info, err := os.Stat(path)
	if err != nil {
		return nil, nil, fmt.Errorf("open commands: %w", err)
	}

	flags := os.O_RDONLY
	if info.Mode()&os.ModeNamedPipe != 0 {
		flags = os.O_RDWR
	}

	file, err := os.OpenFile(path, flags, 0)
	if err != nil {
		return nil, nil, fmt.Errorf("open commands: %w", err)
	}

	return file, func() { _ = file.Close() }, nil
}
