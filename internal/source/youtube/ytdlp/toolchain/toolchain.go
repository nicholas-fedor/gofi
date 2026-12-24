// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package toolchain

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/nicholas-fedor/gofi/internal/cause"
)

// Toolchain is what a probe finds of yt-dlp and the JavaScript runtimes yt-dlp needs to solve
// YouTube's challenges, and what gofi's runs of yt-dlp say of it.
type Toolchain struct {
	// Failure is why yt-dlp's last run failed for a reason of its own, or nil.
	Failure error
	// Ytdlp is yt-dlp itself.
	Ytdlp Tool
	// Runtimes are the supported runtimes on the PATH, in the order yt-dlp prefers them.
	Runtimes []Runtime
	// Outdated reports whether yt-dlp is more than 90 days old.
	Outdated bool
	// Proved reports whether a source's Test played a video through yt-dlp, and yt-dlp did not fail
	// since.
	Proved bool
}

// Health is how yt-dlp is doing.
type Health int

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

// The healths of yt-dlp.
const (
	// Found is a yt-dlp that is installed and has shown no trouble.
	Found Health = iota + 1
	// Proved is a yt-dlp that a source's Test played a video through.
	Proved
	// Missing is a yt-dlp that is not installed.
	Missing
	// Failed is a yt-dlp that does not run, or whose last run failed for a reason of its own.
	Failed
	// NoRuntime is a yt-dlp without a JavaScript runtime it supports.
	NoRuntime
	// Outdated is a yt-dlp more than 90 days old, which YouTube's changes may have broken.
	Outdated
	// RuntimeTooNew is a yt-dlp whose JavaScript runtime is newer than it supports.
	RuntimeTooNew
)

// FreshDays is how many days old a yt-dlp may be before it counts as out of date. yt-dlp has a release at
// least that often, and warns of an older one itself.
const FreshDays = 90

// A runtime prints as its name and version.
var _ fmt.Stringer = (*Runtime)(nil)

// ErrNoYtdlp is returned when yt-dlp is not installed.
var ErrNoYtdlp = cause.New("yt-dlp is not installed", cause.NoYtdlp)

// Health returns how yt-dlp is doing. Of several troubles, it is the one to fix first.
//
// Returns:
//   - Health: the health.
func (t *Toolchain) Health() Health {
	used := t.Runtime()

	switch {
	case t.Ytdlp.Path == "":
		return Missing
	case t.Ytdlp.Err != nil:
		return Failed
	case used == nil:
		// yt-dlp needs a runtime to play YouTube, so the lack of one comes before a run that failed.
		return NoRuntime
	case t.Failure != nil:
		return Failed
	case t.Outdated:
		// A newer yt-dlp may support a newer runtime too.
		return Outdated
	case used.TooNew():
		return RuntimeTooNew
	case t.Proved:
		return Proved
	default:
		return Found
	}
}

// Runtime returns the JavaScript runtime yt-dlp uses. That is the first it prefers whose version
// gofi could read and yt-dlp supports, or that is newer than those.
//
// Returns:
//   - *Runtime: the runtime, or nil when there is none.
func (t *Toolchain) Runtime() *Runtime {
	for i := range t.Runtimes {
		if t.Runtimes[i].Err == nil && !t.Runtimes[i].TooOld() {
			return &t.Runtimes[i]
		}
	}

	return nil
}

// String names the runtime with its version.
//
// Returns:
//   - string: such as deno 2.9.7, or the name alone without a version.
func (r *Runtime) String() string {
	if r.Version == "" {
		return r.Name
	}

	return r.Name + " " + r.Version
}

// TooNew reports whether the runtime is newer than yt-dlp supports.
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
