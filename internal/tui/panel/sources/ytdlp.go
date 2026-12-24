// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package sources

import (
	"context"
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	youtubelogin "github.com/nicholas-fedor/gofi/internal/source/youtube/login"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/ytdlp/toolchain"
	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
	"github.com/nicholas-fedor/gofi/internal/tui/components/sourcecard"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/sources/card"
)

// ytdlpMsg delivers what a look at yt-dlp found.
type ytdlpMsg struct {
	// tools is what it found.
	tools toolchain.Toolchain
}

// How a YouTube card words yt-dlp's state, from the yt-dlp board.
const (
	// ytdlpMissingCopy says yt-dlp is not installed.
	ytdlpMissingCopy = "not found"
	// ytdlpOutdatedCopy says yt-dlp is more than 90 days old.
	ytdlpOutdatedCopy = "out of date"
	// ytdlpFailedCopy says yt-dlp does not run, or that its last run failed.
	ytdlpFailedCopy = "failed"
)

// probeYtdlp looks at yt-dlp for the cards of the YouTube sources.
//
// Returns:
//   - tea.Cmd: the command that looks and delivers a ytdlpMsg, or nil with no YouTube source to show
//     it.
func (s *State) probeYtdlp() tea.Cmd {
	probe := s.deps.Ytdlp

	listed := slices.ContainsFunc(s.deps.Lineup.Sources(), func(src sourcecard.Source) bool {
		return src.Kind == accounts.KindYouTube
	})
	if probe == nil || !listed {
		return nil
	}

	return s.rt.Run(func(ctx context.Context) tea.Msg { return ytdlpMsg{tools: probe(ctx)} })
}

// ytdlpParts returns how a YouTube card shows yt-dlp.
//
// It shows the version of a yt-dlp without trouble, behind a mark once a source's Test played a
// video through it. Trouble takes the version's place. A missing yt-dlp is trouble only for a source
// that needs it.
//
// Parameters:
//   - tools: what the last look at yt-dlp found, or nil before the first.
//   - login: how the source signs in.
//
// Returns:
//   - []card.Part: yt-dlp's name and how it is, or none before the first look.
func ytdlpParts(tools *toolchain.Toolchain, login *youtubelogin.Login) []card.Part {
	if tools == nil {
		return nil
	}

	lead := card.Part{Text: caption.YtdlpLabel + " ", Tone: theme.TextDim}

	switch tools.Health() {
	case toolchain.Proved:
		return []card.Part{
			lead,
			{Text: style.GlyphDone + " ", Tone: theme.Success},
			{Text: tools.Ytdlp.Version, Tone: theme.TextMuted},
		}
	case toolchain.Missing:
		if !login.NeedsYtdlp() {
			return []card.Part{lead, {Text: ytdlpMissingCopy, Tone: theme.TextMuted}}
		}

		return []card.Part{lead, {Text: style.GlyphSignIn + " " + ytdlpMissingCopy, Tone: theme.Warning}}
	case toolchain.Failed:
		return []card.Part{lead, {Text: style.GlyphFailed + " " + ytdlpFailedCopy, Tone: theme.Error}}
	case toolchain.NoRuntime:
		return []card.Part{lead, {Text: style.GlyphSignIn + " " + caption.NoRuntimeCopy, Tone: theme.Warning}}
	case toolchain.Outdated:
		return []card.Part{lead, {Text: style.GlyphSignIn + " " + ytdlpOutdatedCopy, Tone: theme.Warning}}
	default:
		return []card.Part{lead, {Text: tools.Ytdlp.Version, Tone: theme.TextMuted}}
	}
}
