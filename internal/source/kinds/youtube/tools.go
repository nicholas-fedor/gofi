// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

import (
	"errors"
	"strconv"
	"strings"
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

// ErrNoYtdlp is returned when yt-dlp is not installed.
var ErrNoYtdlp = errors.New("yt-dlp is not installed")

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
