// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package doctor

import (
	"fmt"
	"slices"
	"strings"

	"github.com/nicholas-fedor/gofi/internal/source/youtube/ytdlp/toolchain"
)

// What the YouTube checks say about a missing or limited tool.
const (
	// noYtdlpWarn says yt-dlp is missing.
	noYtdlpWarn = "not installed, which YouTube needs"
	// noEJSWarn says yt-dlp loads no challenge scripts.
	noEJSWarn = "yt-dlp lists no yt-dlp-ejs, so its scripts for YouTube's challenges may be missing or out of date"
	// noRuntimeWarn says no supported JavaScript runtime is on the PATH.
	noRuntimeWarn = "none of deno, node, quickjs (qjs) or bun is installed, and yt-dlp needs one to play YouTube"
)

// checkYouTube reports what YouTube needs of the system.
//
// That is yt-dlp and its version, the yt-dlp-ejs scripts it loads, and the JavaScript runtime it
// solves YouTube's challenges with. Each is a warning when missing and never a failure, since gofi
// runs without YouTube.
//
// Parameters:
//   - tools: what [ytdlp.Probe] found.
//
// Returns:
//   - []Check: the yt-dlp, yt-dlp-ejs, and JavaScript runtime checks.
func checkYouTube(tools *toolchain.Toolchain) []Check {
	checks := []Check{ytdlpCheck(&tools.Ytdlp)}

	if tools.Ytdlp.Path != "" {
		ejs := Check{Err: nil, Name: "yt-dlp-ejs", Detail: tools.EJS, Warn: ""}
		if tools.EJS == "" {
			ejs.Warn = noEJSWarn
		}

		checks = append(checks, ejs)
	}

	return append(checks, runtimeCheck(tools.Runtimes))
}

// ytdlpCheck reports yt-dlp.
//
// Parameters:
//   - tool: what was found of yt-dlp.
//
// Returns:
//   - Check: where yt-dlp is and its version, or a warning when it is missing or does not run.
func ytdlpCheck(tool *toolchain.Tool) Check {
	check := Check{Err: nil, Name: "yt-dlp", Detail: "", Warn: ""}

	switch {
	case tool.Path == "":
		check.Warn = noYtdlpWarn
	case tool.Err != nil:
		check.Warn = fmt.Sprintf("%s does not run: %v", tool.Path, tool.Err)
	default:
		check.Detail = tool.Path + " " + tool.Version
	}

	return check
}

// runtimeCheck reports the JavaScript runtime yt-dlp uses, the first supported one in yt-dlp's
// order, with the others found after it.
//
// Parameters:
//   - runtimes: the runtimes on the PATH, in yt-dlp's order.
//
// Returns:
//   - Check: the runtime yt-dlp uses, or a warning when none is installed or supported.
func runtimeCheck(runtimes []toolchain.Runtime) Check {
	check := Check{Err: nil, Name: "js runtime", Detail: "", Warn: ""}

	if len(runtimes) == 0 {
		check.Warn = noRuntimeWarn

		return check
	}

	used := -1

	for i := range runtimes {
		if runtimes[i].Err == nil && !runtimes[i].TooOld() {
			used = i

			break
		}
	}

	if used < 0 {
		check.Warn = "yt-dlp supports none of " + strings.Join(describeAll(runtimes), ", ")

		return check
	}

	described := describeAll(runtimes)
	others := slices.Delete(slices.Clone(described), used, used+1)

	check.Detail = described[used]
	if len(others) > 0 {
		check.Detail += ", also " + strings.Join(others, ", ")
	}

	if rt := &runtimes[used]; rt.TooNew() { //nolint:gosec // The loop above sets used to an index of runtimes.
		check.Warn = fmt.Sprintf("%s %s is newer than %s, the newest %s yt-dlp supports", rt.Name, rt.Version,
			rt.Max, rt.Name)
	}

	return check
}

// describeAll names each runtime with its version, and its limit when yt-dlp does not support
// it.
//
// Parameters:
//   - runtimes: the runtimes.
//
// Returns:
//   - []string: such as deno 2.9.7, node 20.1.0 (older than 22.0.0), or bun 1.4.2 (newer than
//     1.3.14).
func describeAll(runtimes []toolchain.Runtime) []string {
	described := make([]string, 0, len(runtimes))

	for i := range runtimes {
		rt := &runtimes[i]
		text := rt.Name

		switch {
		case rt.Err != nil:
			text += " (version unknown)"
		case rt.Version == "":
			// QuickJS has no --version, so gofi names it alone.
		case rt.TooOld():
			text += " " + rt.Version + " (older than " + rt.Min + ")"
		case rt.TooNew():
			text += " " + rt.Version + " (newer than " + rt.Max + ")"
		default:
			text += " " + rt.Version
		}

		described = append(described, text)
	}

	return described
}
