// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	sourcecmd "github.com/nicholas-fedor/gofi/internal/cli/cmd/source"
	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/scrobble/lastfm"
	"github.com/nicholas-fedor/gofi/internal/scrobble/listenbrainz"
	"github.com/nicholas-fedor/gofi/internal/source/jellyfin"
	"github.com/nicholas-fedor/gofi/internal/source/plex"
	"github.com/nicholas-fedor/gofi/internal/source/soundcloud"
	"github.com/nicholas-fedor/gofi/internal/source/subsonic"
	"github.com/nicholas-fedor/gofi/internal/source/youtube"

	"github.com/nicholas-fedor/gofi/internal/cli/cmd"
)

// Exit codes.
const (
	// exitFailure reports a failed generation.
	exitFailure = 1
	// exitUsage reports bad flags, as the flag package does.
	exitUsage = 2
)

// defaultOut is the directory the pages are written to when -out is not given: the CLI
// reference section of the Hugo site under docs.
const defaultOut = "./docs/content/cli-reference"

// main writes the CLI reference and exits with the status of the run.
func main() {
	os.Exit(run(os.Args[1:], os.Stderr))
}

// run parses the flags and writes the CLI reference.
//
// Parameters:
//   - args: the arguments after the program name.
//   - stderr: where flag errors and the generation failure are reported.
//
// Returns:
//   - int: 0 on success, 1 when generation fails, 2 for bad flags.
func run(args []string, stderr io.Writer) int {
	flags := flag.NewFlagSet("docgen", flag.ContinueOnError)
	flags.SetOutput(stderr)

	out := flags.String("out", defaultOut, "directory to write the Hugo pages to")

	err := flags.Parse(args)
	if err != nil {
		return exitUsage
	}

	err = document(*out)
	if err != nil {
		_, _ = fmt.Fprintln(stderr, "docgen:", err)

		return exitFailure
	}

	return 0
}

// document writes the reference of gofi's command tree into out. The completion command is added
// the way cobra adds it when the binary runs. The pages show the bootstrap flags' built-in
// defaults, since the environment reaches the flags only when a command runs.
//
// Parameters:
//   - out: the output directory.
//
// Returns:
//   - error: the failure to write a page.
func document(out string) error {
	// The reference documents the commands without running them, so no player is built. The kinds
	// declare what the source commands' help names, such as SoundCloud's redirect address, and
	// sign in to nothing here. The scrobbling services name the scrobble commands and call nothing either.
	tree := cmd.NewRootCmd(sourcecmd.Deps{
		Kinds: map[string]accounts.Kind{
			accounts.KindSubsonic:   subsonic.Kind{},
			accounts.KindJellyfin:   jellyfin.Kind{Poll: 0, FFmpeg: false},
			accounts.KindPlex:       plex.Kind{TV: "", Poll: 0},
			accounts.KindSoundCloud: soundcloud.Kind{Listen: "", Base: ""},
			accounts.KindYouTube: youtube.Kind{
				Find: nil, Ends: youtube.Endpoints{Google: "", LoopbackMedia: false}, Poll: 0,
			},
		},
		Ytdlp: nil,
	}, scrobble.Services{
		listenbrainz.NewService(listenbrainz.DefaultURL), lastfm.NewService(lastfm.DefaultURL),
	}, nil, nil)
	tree.InitDefaultCompletionCmd()

	return generate(tree, out)
}
