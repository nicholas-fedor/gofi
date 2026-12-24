// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package doctor

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	youtubelogin "github.com/nicholas-fedor/gofi/internal/source/youtube/login"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/ytdlp/toolchain"
)

// YtdlpProber looks for yt-dlp and for what it needs, as [ytdlp.Runner] does.
type YtdlpProber interface {
	// EJS returns the version of the yt-dlp-ejs scripts yt-dlp loads, or "" for none.
	EJS(ctx context.Context) string
	// Probe finds yt-dlp and the JavaScript runtimes, and tells how yt-dlp is doing.
	Probe(ctx context.Context) toolchain.Toolchain
}

// YouTube checks yt-dlp, which the YouTube sources read browser cookies and live streams through.
type YouTube struct {
	// Ytdlp looks for yt-dlp.
	Ytdlp YtdlpProber
	// Accounts lists the user's sources.
	Accounts func(ctx context.Context) ([]accounts.Account, error)
}

// ytdlpName is what the report calls the check of yt-dlp.
const ytdlpName = "yt-dlp"

// What the YouTube checks say about a missing or limited tool.
const (
	// noYtdlp says yt-dlp is missing and that no source needs it.
	noYtdlp = "not installed, optional"
	// noYtdlpWarn says yt-dlp is missing while a source needs it.
	noYtdlpWarn = "not installed, which browser cookies need"
	// noEJSWarn says yt-dlp loads no challenge scripts.
	noEJSWarn = "yt-dlp lists no yt-dlp-ejs, so its scripts for YouTube's challenges may be missing or out of date"
	// noRuntimeWarn says no supported JavaScript runtime is on the PATH.
	noRuntimeWarn = "none of deno, node, quickjs (qjs), or bun is installed, and yt-dlp needs one to play YouTube"
)

// Checks reports yt-dlp, the yt-dlp-ejs scripts it loads, and the JavaScript runtime it solves
// YouTube's challenges with. Without yt-dlp, it reports that alone.
//
// Trouble with one is a warning at most, since gofi plays most of YouTube without yt-dlp. A missing yt-dlp
// is a warning only when a source reads browser cookies.
//
// Parameters:
//   - ctx: bounds the programs it runs and the listing of the sources.
//
// Returns:
//   - []Check: the checks.
func (y YouTube) Checks(ctx context.Context) []Check {
	var (
		wg      sync.WaitGroup
		scripts string
	)

	// Each runs yt-dlp once, for a quarter of a second or more.
	wg.Go(func() { scripts = y.Ytdlp.EJS(ctx) })

	tools := y.Ytdlp.Probe(ctx)

	wg.Wait()

	if tools.Health() == toolchain.Missing {
		return []Check{y.missing(ctx)}
	}

	ejs := Check{Err: nil, Name: "yt-dlp-ejs", Detail: scripts, Warn: ""}
	if ejs.Detail == "" {
		ejs.Warn = noEJSWarn
	}

	return []Check{ytdlpCheck(&tools), ejs, runtimeCheck(&tools)}
}

// missing reports that yt-dlp is not installed.
//
// Parameters:
//   - ctx: bounds the listing of the sources.
//
// Returns:
//   - Check: a warning when a source reads browser cookies or the sources cannot be listed.
func (y YouTube) missing(ctx context.Context) Check {
	check := Check{Err: nil, Name: ytdlpName, Detail: noYtdlp, Warn: ""}

	all, err := y.Accounts(ctx)

	switch {
	case err != nil:
		check.Warn = "not installed, and the sources were not read: " + err.Error()
	case slices.ContainsFunc(all, needsYtdlp):
		check.Warn = noYtdlpWarn
	default:
		// The sources do without yt-dlp.
	}

	return check
}

// needsYtdlp reports whether a source works only with yt-dlp.
//
// Parameters:
//   - acct: the source.
//
// Returns:
//   - bool: true for a YouTube source that says so, and false for one whose sign-in gofi cannot read.
func needsYtdlp(acct accounts.Account) bool {
	login, err := youtubelogin.Of(&acct)

	return err == nil && login.NeedsYtdlp()
}

// ytdlpCheck reports a yt-dlp that is installed.
//
// Parameters:
//   - tools: what was found.
//
// Returns:
//   - Check: where yt-dlp is and its version, or a warning when it does not run, its last run failed,
//     or it is out of date.
func ytdlpCheck(tools *toolchain.Toolchain) Check {
	tool := &tools.Ytdlp
	check := Check{Err: nil, Name: ytdlpName, Detail: tool.Path + " " + tool.Version, Warn: ""}

	switch {
	case tool.Err != nil:
		check.Detail = tool.Path
		check.Warn = fmt.Sprintf("%s does not run: %v", tool.Path, tool.Err)
	case tools.Failure != nil:
		check.Warn = check.Detail + " failed on its last run, so update it: " + tools.Failure.Error()
	case tools.Outdated:
		check.Warn = fmt.Sprintf("%s is more than %d days old, so update it", check.Detail, toolchain.FreshDays)
	default:
		// yt-dlp has shown no trouble.
	}

	return check
}

// runtimeCheck reports the JavaScript runtime yt-dlp uses, with the others found after it.
//
// Parameters:
//   - tools: what was found.
//
// Returns:
//   - Check: the runtime yt-dlp uses, or a warning when none is installed or supported.
func runtimeCheck(tools *toolchain.Toolchain) Check {
	check := Check{Err: nil, Name: "js runtime", Detail: "", Warn: ""}

	if len(tools.Runtimes) == 0 {
		check.Warn = noRuntimeWarn

		return check
	}

	used := tools.Runtime()
	if used == nil {
		check.Warn = "yt-dlp supports none of " + strings.Join(describeAll(tools.Runtimes), ", ")

		return check
	}

	others := slices.DeleteFunc(slices.Clone(tools.Runtimes), func(rt toolchain.Runtime) bool {
		return rt.Name == used.Name
	})

	check.Detail = describe(used)
	if len(others) > 0 {
		check.Detail += ", also " + strings.Join(describeAll(others), ", ")
	}

	if used.TooNew() {
		check.Warn = fmt.Sprintf("%s %s is newer than %s, the newest %s yt-dlp supports", used.Name, used.Version,
			used.Max, used.Name)
	}

	return check
}

// describeAll describes each runtime.
//
// Parameters:
//   - runtimes: the runtimes.
//
// Returns:
//   - []string: the descriptions, in the same order.
func describeAll(runtimes []toolchain.Runtime) []string {
	described := make([]string, 0, len(runtimes))

	for i := range runtimes {
		described = append(described, describe(&runtimes[i]))
	}

	return described
}

// describe names a runtime with its version, and its limit when yt-dlp does not support it.
//
// Parameters:
//   - rt: the runtime.
//
// Returns:
//   - string: such as deno 2.9.7, node 20.1.0 (older than 22.0.0), or bun 1.4.2 (newer than 1.3.14).
func describe(rt *toolchain.Runtime) string {
	switch {
	case rt.Err != nil:
		return rt.Name + " (version unknown)"
	case rt.Version == "":
		// QuickJS has no --version, so gofi names it alone.
		return rt.Name
	case rt.TooOld():
		return rt.Name + " " + rt.Version + " (older than " + rt.Min + ")"
	case rt.TooNew():
		return rt.Name + " " + rt.Version + " (newer than " + rt.Max + ")"
	default:
		return rt.Name + " " + rt.Version
	}
}
