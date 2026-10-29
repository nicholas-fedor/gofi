// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package ytdlp

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"regexp"
	"strings"
	"time"

	youtubekind "github.com/nicholas-fedor/gofi/internal/source/kinds/youtube"
)

// lookFunc finds a program on the PATH, as [exec.LookPath] does.
type lookFunc func(file string) (string, error)

// runtimeSpec is a JavaScript runtime yt-dlp supports, as its EJS guide lists it.
type runtimeSpec struct {
	// name names it.
	name string
	// file is its executable's name.
	file string
	// prefix comes before the version in what --version prints.
	prefix string
	// minVersion is the oldest version yt-dlp supports.
	minVersion string
	// maxVersion is the newest version yt-dlp supports, or "".
	maxVersion string
	// asks reports whether gofi asks it for its version.
	asks bool
}

// probeTimeout bounds each program gofi doctor runs.
const probeTimeout = 10 * time.Second

var (
	// errNoVersion is returned for a runtime whose --version prints no version.
	errNoVersion = errors.New("printed no version")
	// runtimeSpecs lists the runtimes yt-dlp supports, in the order it prefers them.
	runtimeSpecs = []runtimeSpec{
		{name: "deno", file: "deno", prefix: "deno ", minVersion: "2.3.0", maxVersion: "", asks: true},
		{name: "node", file: "node", prefix: "v", minVersion: "22.0.0", maxVersion: "", asks: true},
		{name: "quickjs", file: "qjs", prefix: "", minVersion: "2023.12.9", maxVersion: "", asks: false},
		{name: "bun", file: "bun", prefix: "", minVersion: "1.2.11", maxVersion: "1.3.14", asks: true},
	}
	// ejsLibrary finds the yt-dlp-ejs version in yt-dlp's list of optional libraries.
	ejsLibrary = regexp.MustCompile(`yt_dlp_ejs-(\d[0-9A-Za-z.]*)`)
)

// Probe finds yt-dlp, the yt-dlp-ejs scripts it loads, and the JavaScript runtimes on the
// PATH. It runs yt-dlp only for its version and its debug header, which reach nothing. It runs
// each runtime only with --version, and QuickJS not at all.
//
// Parameters:
//   - ctx: bounds the runs.
//
// Returns:
//   - Toolchain: what was found.
func Probe(ctx context.Context) youtubekind.Toolchain {
	return probeWith(ctx, exec.LookPath, exec.CommandContext)
}

// probeWith finds the toolchain with the lookups and processes given.
//
// Parameters:
//   - ctx: bounds the runs.
//   - look: finds a program on the PATH.
//   - command: builds each process.
//
// Returns:
//   - Toolchain: what was found.
func probeWith(ctx context.Context, look lookFunc, command CommandFunc) youtubekind.Toolchain {
	found := youtubekind.Toolchain{Ytdlp: youtubekind.Tool{Err: nil, Path: "", Version: ""}, EJS: "", Runtimes: nil}

	path, err := look(Program)
	if err != nil {
		found.Ytdlp.Err = fmt.Errorf("%w: %w", youtubekind.ErrNoYtdlp, err)
	} else {
		runner := NewRunner(path, command)

		found.Ytdlp.Path = path
		found.Ytdlp.Version, found.Ytdlp.Err = runner.Version(ctx)
		found.EJS = runner.ejs(ctx)
	}

	for _, spec := range runtimeSpecs {
		runtimePath, lookErr := look(spec.file)
		if lookErr != nil {
			continue
		}

		rt := youtubekind.Runtime{
			Err: nil, Name: spec.name, Path: runtimePath, Version: "", Min: spec.minVersion, Max: spec.maxVersion,
		}

		if spec.asks {
			rt.Version, rt.Err = askVersion(ctx, command, runtimePath, spec.prefix)
		}

		found.Runtimes = append(found.Runtimes, rt)
	}

	return found
}

// ejs returns the version of the yt-dlp-ejs scripts yt-dlp loads, from its debug header.
//
// Parameters:
//   - ctx: bounds the run.
//
// Returns:
//   - string: the version, or "" when yt-dlp lists none.
func (r *Runner) ejs(ctx context.Context) string {
	ctx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()

	cmd, stderr := r.prepare(ctx, probeArgs())

	// With no link, yt-dlp prints its header and fails, and the header is all gofi reads.
	_ = cmd.Run() //nolint:errcheck // yt-dlp exits with an error when no link is named.

	match := ejsLibrary.FindStringSubmatch(stderr.String())
	if match == nil {
		return ""
	}

	return match[1]
}

// askVersion runs a runtime with --version and reads the version it prints.
//
// Parameters:
//   - ctx: bounds the run.
//   - command: builds the process.
//   - path: the runtime.
//   - prefix: comes before the version, such as v for node.
//
// Returns:
//   - string: the version, such as 2.9.7.
//   - error: a failure that says the runtime printed no version, or the run's failure.
func askVersion(ctx context.Context, command CommandFunc, path, prefix string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()

	runner := NewRunner(path, command)

	out, err := runner.Output(ctx, []string{"--version"})
	if err != nil {
		return "", fmt.Errorf("run %s --version: %w", path, err)
	}

	line, _, _ := strings.Cut(strings.TrimSpace(string(out)), "\n")

	version, ok := strings.CutPrefix(strings.TrimSpace(line), prefix)
	if !ok || version == "" {
		return "", fmt.Errorf("run %s --version: %w", path, errNoVersion)
	}

	version, _, _ = strings.Cut(version, " ")

	return version, nil
}

// probeArgs returns the run that prints yt-dlp's debug header and reaches nothing. The header
// names yt-dlp's version and the optional libraries it loads, such as yt-dlp-ejs. The run
// enables no JavaScript runtime, so no runtime runs. It reads no cookies and loads no plugins.
//
// Returns:
//   - []string: the arguments.
func probeArgs() []string {
	return []string{"--ignore-config", "--no-plugin-dirs", "--verbose", "--no-js-runtimes"}
}
