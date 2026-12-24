// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package ytdlp

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/nicholas-fedor/gofi/internal/source/youtube/ytdlp/toolchain"
)

// runtimeSpec is a JavaScript runtime yt-dlp supports.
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

const (
	// probeTimeout bounds each program a probe runs.
	probeTimeout = 10 * time.Second
	// versionDate is how the first ten characters of yt-dlp's version give its date.
	versionDate = "2006.01.02"
)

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

// EJS returns the version of the yt-dlp-ejs scripts yt-dlp loads, which solve YouTube's challenges. It
// reads yt-dlp's debug header, which contacts nothing.
//
// Parameters:
//   - ctx: bounds the run, which takes 10 seconds at most.
//
// Returns:
//   - string: the version, or "" when yt-dlp lists none or is not installed.
func (r *Runner) EJS(ctx context.Context) string {
	found, err := r.find()
	if err != nil {
		return ""
	}

	ctx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()

	cmd, stderr := found.prepare(ctx, probeArgs())

	// With no link, yt-dlp prints its header and fails, and the header is all gofi reads.
	_ = cmd.Run() //nolint:errcheck // yt-dlp exits with an error when no link is named.

	match := ejsLibrary.FindStringSubmatch(stderr.String())
	if match == nil {
		return ""
	}

	return match[1]
}

// Probe finds yt-dlp and the JavaScript runtimes on the PATH, and tells what gofi's own runs say of
// yt-dlp.
//
// It runs yt-dlp and each runtime for the version alone, which contacts nothing, and QuickJS not at
// all.
//
// Parameters:
//   - ctx: bounds the runs, which take 15 seconds each at most.
//
// Returns:
//   - toolchain.Toolchain: what was found.
func (r *Runner) Probe(ctx context.Context) toolchain.Toolchain {
	r.mu.Lock()

	found := toolchain.Toolchain{
		Failure: r.failure, Ytdlp: toolchain.Tool{Err: nil, Path: "", Version: ""}, Runtimes: nil, Outdated: false,
		Proved: r.proved,
	}

	r.mu.Unlock()

	found.Ytdlp.Path, found.Ytdlp.Err = r.Path()
	if found.Ytdlp.Err == nil {
		found.Ytdlp.Version, found.Ytdlp.Err = r.Version(ctx)
		found.Outdated = outdated(found.Ytdlp.Version, time.Now())
	}

	for _, spec := range runtimeSpecs {
		path, err := r.look(spec.file)
		if err != nil {
			continue
		}

		rt := toolchain.Runtime{
			Err: nil, Name: spec.name, Path: path, Version: "", Min: spec.minVersion, Max: spec.maxVersion,
		}

		if spec.asks {
			rt.Version, rt.Err = askVersion(ctx, program{command: r.command, path: path}, spec.prefix)
		}

		found.Runtimes = append(found.Runtimes, rt)
	}

	return found
}

// askVersion runs a runtime with --version and reads the version it prints.
//
// Parameters:
//   - ctx: bounds the run.
//   - from: the runtime.
//   - prefix: comes before the version, such as v for node.
//
// Returns:
//   - string: the version, such as 2.9.7.
//   - error: a failure that says the runtime printed no version, or the run's failure.
func askVersion(ctx context.Context, from program, prefix string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()

	cmd, _ := from.prepare(ctx, []string{"--version"})

	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("run %s --version: %w", from.path, err)
	}

	line, _, _ := strings.Cut(strings.TrimSpace(string(out)), "\n")

	version, ok := strings.CutPrefix(strings.TrimSpace(line), prefix)
	if !ok || version == "" {
		return "", fmt.Errorf("run %s --version: %w", from.path, errNoVersion)
	}

	version, _, _ = strings.Cut(version, " ")

	return version, nil
}

// outdated reports whether a version of yt-dlp is out of date.
//
// Parameters:
//   - version: the version, which starts with its date, such as 2026.08.19.
//   - now: the time now.
//
// Returns:
//   - bool: whether the version is more than 90 days old, or false for one without a date.
func outdated(version string, now time.Time) bool {
	if len(version) < len(versionDate) {
		return false
	}

	released, err := time.Parse(versionDate, version[:len(versionDate)])

	return err == nil && now.Sub(released) > toolchain.FreshDays*24*time.Hour
}

// probeArgs returns the run that prints yt-dlp's debug header and contacts nothing. The header
// names yt-dlp's version and the optional libraries it loads, such as yt-dlp-ejs. The run enables
// no JavaScript runtime, reads no cookies, and loads no plugins.
//
// Returns:
//   - []string: the arguments.
func probeArgs() []string {
	return []string{"--ignore-config", "--no-plugin-dirs", "--verbose", "--no-js-runtimes"}
}
