// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package accounts

import (
	"slices"
	"time"

	"github.com/nicholas-fedor/gofi/internal/source/youtube/ytdlp/toolchain"

	"github.com/nicholas-fedor/gofi/e2e/fake/googletest"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/browsers"
)

// The boards' Google sign-in, yt-dlp, and browsers.
const (
	// BoardClientID is the OAuth client ID the Add YouTube board shows cut short.
	BoardClientID = "104372688193-k2v9q3l0hbn5r8d2vjq7m4c1s6a0e.apps.googleusercontent.com"
	// BoardClientSecret is the OAuth client secret of 20 characters, which the board masks.
	BoardClientSecret = "GOCSPX-boardSecret01"
	// BoardGoogleLeft is how long the code of the Google code board has left.
	BoardGoogleLeft = 29*time.Minute + 41*time.Second
	// boardYtdlpVersion is the version of yt-dlp the boards name.
	boardYtdlpVersion = "2026.08.19"
	// BoardBraveProfile is the profile the boards find in Brave.
	BoardBraveProfile = "Default"
	// BoardZenProfile is the profile the boards find in Zen.
	BoardZenProfile = "Default (release)"
	// GoogleCodeLife is how long the fake Google's codes are valid.
	GoogleCodeLife = 30 * time.Minute
)

// BoardToolchain returns what the boards' check of yt-dlp finds, which is yt-dlp 2026.08.19 and
// Deno 2.9.7.
//
// Returns:
//   - toolchain.Toolchain: the toolchain.
func BoardToolchain() toolchain.Toolchain {
	deno := toolchain.Runtime{Err: nil, Name: "deno", Path: "/usr/bin/deno", Version: "2.9.7", Min: "2.3.0", Max: ""}

	return toolchain.Toolchain{
		Ytdlp:    toolchain.Tool{Err: nil, Path: "/usr/bin/yt-dlp", Version: boardYtdlpVersion},
		Runtimes: []toolchain.Runtime{deno}, Outdated: false, Failure: nil, Proved: false,
	}
}

// BoardBrowsers returns the browsers the boards find on the computer. Brave and Zen come first,
// with a profile each. Every other browser gofi reads cookies from follows as not found, in the
// order [browsers.Find] lists them.
//
// Returns:
//   - []browsers.Found: the browsers.
func BoardBrowsers() []browsers.Found {
	found := []browsers.Found{
		{Browser: "brave", Profiles: []string{BoardBraveProfile}, Found: true},
		{Browser: "zen", Profiles: []string{BoardZenProfile}, Found: true},
	}

	for _, name := range slices.Concat(browsers.Names(), browsers.Forks()) {
		if name != "brave" && name != "zen" {
			found = append(found, browsers.Found{Browser: name, Profiles: nil, Found: false})
		}
	}

	return found
}

// nickChannel returns the options of the boards' fake Google, whose account's channel is nick's.
//
// Returns:
//   - *googletest.Options: the options.
func nickChannel() *googletest.Options {
	var nick googletest.Options

	nick.Channel = "nick"

	return &nick
}
