// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package ytdlp

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Toolchain is what gofi doctor finds of yt-dlp and the JavaScript runtimes yt-dlp needs to
// solve YouTube's challenges.
type Toolchain struct {
	// Ytdlp is yt-dlp itself.
	Ytdlp Tool
	// EJS is the version of the yt-dlp-ejs challenge scripts yt-dlp loads, or "" when it loads
	// none or yt-dlp is not installed.
	EJS string
	// Runtimes are the supported runtimes on the PATH, in the order yt-dlp prefers them.
	Runtimes []Runtime
}

// Tool is a program gofi looked for on the PATH.
type Tool struct {
	// Err is why it was not found or its version could not be read, or nil.
	Err error
	// Path is where it was found, or "".
	Path string
	// Version is its version, or "".
	Version string
}

// Runtime is a JavaScript runtime found on the PATH.
type Runtime struct {
	// Err is why its version could not be read, or nil.
	Err error
	// Name names it, such as deno.
	Name string
	// Path is where it was found.
	Path string
	// Version is its version, or "" for one gofi does not ask, such as QuickJS, which has no
	// --version.
	Version string
	// Min is the oldest version yt-dlp supports.
	Min string
	// Max is the newest version yt-dlp supports, or "" for no limit.
	Max string
}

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
// PATH. It runs yt-dlp only for its version and its debug header, which reach nothing, and
// each runtime only with --version, and QuickJS not at all.
//
// Parameters:
//   - ctx: bounds the runs.
//
// Returns:
//   - Toolchain: what was found.
func Probe(ctx context.Context) Toolchain {
	return probeWith(ctx, exec.LookPath, exec.CommandContext)
}

// TooNew reports whether the runtime is newer than yt-dlp supports, as Bun past 1.3.14 is.
//
// Returns:
//   - bool: whether its version is known and above Max.
func (r *Runtime) TooNew() bool {
	return r.Version != "" && r.Max != "" && compareVersions(r.Version, r.Max) > 0
}

// TooOld reports whether the runtime is older than yt-dlp supports.
//
// Returns:
//   - bool: whether its version is known and below Min.
func (r *Runtime) TooOld() bool {
	return r.Version != "" && compareVersions(r.Version, r.Min) < 0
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
func probeWith(ctx context.Context, look lookFunc, command CommandFunc) Toolchain {
	found := Toolchain{Ytdlp: Tool{Err: nil, Path: "", Version: ""}, EJS: "", Runtimes: nil}

	path, err := look(Program)
	if err != nil {
		found.Ytdlp.Err = fmt.Errorf("%w: %w", ErrNoYtdlp, err)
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

		rt := Runtime{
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
//   - error: errNoVersion, or the run's failure.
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

// compareVersions compares two dotted versions number by number, reading each number's leading
// digits.
//
// Parameters:
//   - left: one version, such as 22.11.0.
//   - right: the other.
//
// Returns:
//   - int: negative when left is older, positive when it is newer, and 0 for the same.
func compareVersions(left, right string) int {
	lefts, rights := strings.Split(left, "."), strings.Split(right, ".")

	for i := range max(len(lefts), len(rights)) {
		diff := versionPart(lefts, i) - versionPart(rights, i)
		if diff != 0 {
			return diff
		}
	}

	return 0
}

// versionPart returns one number of a version.
//
// Parameters:
//   - parts: the version's numbers.
//   - i: which.
//
// Returns:
//   - int: the number's leading digits as a number, or 0 for a missing one.
func versionPart(parts []string, i int) int {
	if i >= len(parts) {
		return 0
	}

	part := parts[i]

	end := 0
	for end < len(part) && part[end] >= '0' && part[end] <= '9' {
		end++
	}

	number, err := strconv.Atoi(part[:end])
	if err != nil {
		return 0
	}

	return number
}

// probeArgs returns the run that prints yt-dlp's debug header, which names its version and the
// optional libraries it loads, such as yt-dlp-ejs, and reaches nothing. It enables no
// JavaScript runtime, so no runtime runs, and it reads no cookies and loads no plugins.
//
// Returns:
//   - []string: the arguments.
func probeArgs() []string {
	return []string{"--ignore-config", "--no-plugin-dirs", "--verbose", "--no-js-runtimes"}
}
