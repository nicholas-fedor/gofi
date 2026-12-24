// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package sources

import (
	"errors"
	"strconv"
	"strings"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/format"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/source"
	youtubelogin "github.com/nicholas-fedor/gofi/internal/source/youtube/login"
	"github.com/nicholas-fedor/gofi/internal/tui/components/box"
	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
	"github.com/nicholas-fedor/gofi/internal/tui/components/sourcecard"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/sources/card"
)

// Copy of the YouTube card.
const (
	// playlistWord is what a YouTube card counts.
	playlistWord = "playlist"
	// googleOffCopy names a Google account whose client and token the source keeps but does not
	// use.
	googleOffCopy = "Google account off"
)

// albums describes how many albums a source lists, such as "498 albums".
//
// Parameters:
//   - key: the key of the source.
//
// Returns:
//   - string: the description, or "" until a listing of the source has counted them.
func (s *State) albums(key string) string {
	total, ok := s.deps.Lineup.Albums(key)
	if !ok {
		return ""
	}

	return format.Plural(total, "album")
}

// cards returns the cards of every source, in display order, with the cursor's card focused.
//
// Returns:
//   - []card.Card: the cards.
func (s *State) cards() []card.Card {
	list := s.deps.Lineup.Sources()
	cursor := max(min(s.cursor, len(list)-1), 0)
	cards := make([]card.Card, 0, len(list))

	for i := range list {
		src := &list[i]

		var shown card.Card

		switch {
		case src.Local:
			shown = s.localCard(src)
		case src.Kind == accounts.KindYouTube:
			shown = s.youtubeCard(src)
		case src.Kind == accounts.KindSoundCloud:
			shown = s.soundcloudCard(src)
		default:
			shown = s.serverCard(src)
		}

		shown.Focused = i == cursor
		cards = append(cards, shown)
	}

	return cards
}

// links reports whether a server signs in by linking, such as a Plex server.
//
// Parameters:
//   - src: the server.
//
// Returns:
//   - bool: whether it links.
func (s *State) links(src *sourcecard.Source) bool {
	decl := accounts.DeclarationOf(src.Kind, s.deps.Declarer)

	return decl.Links()
}

// localBadge returns how the local files' card shows their status, which is the scan while it runs
// and ready otherwise.
//
// Returns:
//   - sourcecard.Badge: the mark, the word, and their color.
func (s *State) localBadge() sourcecard.Badge {
	if s.local.Scanning {
		return sourcecard.Badge{
			Mark: style.GlyphStatus, Word: scanningCopy + " " + strconv.Itoa(s.local.Percent) + "%", Tone: theme.Accent,
		}
	}

	return sourcecard.Badge{Mark: style.GlyphStatus, Word: readyCopy, Tone: theme.Success}
}

// localCard returns the card of the local files. It shows the music folders, the albums once a
// listing has counted them, how the folders are kept current, and whether they are in search.
//
// The scan is the status while it runs. The folders read watching for changes while gofi watches
// every one. They read "checking every 15 min", with the minutes from the settings, while gofi
// checks any on a timer.
//
// A missing folder, such as a share that is not mounted, reads folder missing and tracks kept in
// place of either. With local.watch off, they read none of it.
//
// Its one button is Edit, which opens the Settings view's Library section.
//
// Parameters:
//   - src: the local files.
//
// Returns:
//   - card.Card: the card.
func (s *State) localCard(src *sourcecard.Source) card.Card {
	parts := make([]string, 0, len(s.details.folders))
	for _, folder := range s.details.folders {
		parts = append(parts, format.HomePath(folder))
	}

	watching := ""

	switch {
	case s.local.Missing:
		watching = format.Join(sourcecard.MissingFolderCopy, tracksKeptCopy)
	case s.local.Watching:
		watching = sourcecard.WatchingCopy
	case s.local.Poll > 0:
		watching = sourcecard.Polling(s.local.Poll)
	default:
		// The folders are not watched, or the watch has not reported yet.
	}

	return card.Card{
		Status: s.localBadge(), Name: src.Name, Kind: sourcecard.FilesCopy,
		Details: format.Join(strings.Join(parts, style.Separator), s.albums(src.Key), watching, src.SearchWord()),
		Stored:  noCredentials(), Tool: nil, Buttons: []string{editButtonCopy}, Focused: false,
	}
}

// serverCard returns the card of a server, with its address and user, its albums once a listing has
// counted them, and whether it is in search.
//
// A server of a kind that signs in by linking, such as Plex, says it needs linking again in place
// of its address. Its first button signs in again to a server that needs it and tests any other,
// and Edit and Remove follow it.
//
// Parameters:
//   - src: the server.
//
// Returns:
//   - card.Card: the card.
func (s *State) serverCard(src *sourcecard.Source) card.Card {
	acct := s.details.servers[src.Key]
	shown := format.Join(acct.URL, acct.User, s.albums(src.Key), src.SearchWord())
	button := caption.TestCopy

	if src.Status == source.StatusSignIn {
		button = caption.SignInCopy

		if s.links(src) {
			shown = format.Join(notLinkedLead, src.SearchWord())
		}
	}

	return card.Card{
		Status: s.statusOf(src), Name: src.Name, Kind: src.KindName(), Details: shown, Stored: s.stored(src),
		Tool: nil, Buttons: []string{button, editButtonCopy, box.RemoveCopy}, Focused: false,
	}
}

// stored returns where a source's credentials are kept, which is where the settings say unless the
// secrets store has lost them.
//
// Parameters:
//   - src: the source.
//
// Returns:
//   - card.Part: the place, or no text while the settings are not read.
func (s *State) stored(src *sourcecard.Source) card.Part {
	if errors.Is(src.Err, secrets.ErrNotFound) {
		return noCredentials()
	}

	return card.Part{Text: sourcecard.BackendName(s.details.backend), Tone: theme.TextMuted}
}

// statusOf returns how a server's card shows its status, which is checking while a test runs and
// otherwise the status of its last call.
//
// Parameters:
//   - src: the server.
//
// Returns:
//   - sourcecard.Badge: the mark, the word, and their color.
func (s *State) statusOf(src *sourcecard.Source) sourcecard.Badge {
	if _, running := s.testing[src.Key]; running {
		return sourcecard.Badge{Mark: style.GlyphLoading, Word: sourcecard.CheckingCopy, Tone: theme.Accent}
	}

	switch src.Status {
	case source.StatusConnected:
		return sourcecard.Badge{Mark: style.GlyphStatus, Word: connectedCopy, Tone: theme.Success}
	case source.StatusSignIn:
		word := sourcecard.SignInCopy
		if s.links(src) {
			word = sourcecard.NotLinkedCopy
		}

		return sourcecard.Badge{Mark: style.GlyphSignIn, Word: word, Tone: theme.Warning}
	case source.StatusOffline:
		return sourcecard.Badge{Mark: style.GlyphFailed, Word: sourcecard.OfflineCopy, Tone: theme.Error}
	default:
		// A server not checked yet gets the dim dot, as in the sidebar.
		return sourcecard.Badge{Mark: style.GlyphStatus, Word: notCheckedCopy, Tone: theme.TextDim}
	}
}

// soundcloudCard returns the card of a SoundCloud source. It shows its host, the account's
// username, whether it is in search, and its playlists, Likes and Reposts among them.
//
// The username and the count come from the source's last test. Until a test has read them, they
// come from the account and the listing that counted the playlists.
//
// Its credentials live where the settings say, unless the secrets store lost them.
//
// It offers Sign in after Test at all times, so a sign-in SoundCloud refuses can be renewed, and
// then Edit and Remove.
//
// Parameters:
//   - src: the source.
//
// Returns:
//   - card.Card: the card.
func (s *State) soundcloudCard(src *sourcecard.Source) card.Card {
	summary, known := s.summaries[src.Key]

	user := s.details.servers[src.Key].User
	if known && summary.User != "" {
		user = summary.User
	}

	parts := []string{src.Host, user}

	switch total, counted := s.deps.Lineup.Playlists(src.Key); {
	case known && summary.Counted:
		parts = append(parts, format.Plural(summary.Playlists, playlistWord))
	case counted:
		parts = append(parts, format.Plural(total, playlistWord))
	default:
		// No test or listing has counted the playlists yet.
	}

	return card.Card{
		Status: s.statusOf(src), Name: src.Name, Kind: src.KindName(),
		Details: format.Join(append(parts, src.SearchWord())...), Stored: s.stored(src), Tool: nil,
		Buttons: []string{caption.TestCopy, caption.SignInCopy, editButtonCopy, box.RemoveCopy}, Focused: false,
	}
}

// youtubeCard returns the card of a YouTube source. It shows its host and how it reaches the
// account.
//
// The card of a source with browser cookies and a Google account shows both ways. A Google account
// turned off whose client and token the source keeps is named too.
//
// The card shows the playlists once a listing has counted them, and whether the source is in
// search.
//
// Only a Google account keeps credentials, whether it is on or off, which live where the settings
// say. How yt-dlp is follows them.
//
// The card of a source whose Google account is on, beside cookies or not, offers Sign in after
// Test, to renew a sign-in Google refuses. Browser cookies alone and a Google account turned off
// offer Test without Sign in, since a browser's session is signed in to in the browser.
//
// Edit and Remove end every card.
//
// Parameters:
//   - src: the source.
//
// Returns:
//   - card.Card: the card.
func (s *State) youtubeCard(src *sourcecard.Source) card.Card {
	login, known := s.details.logins[src.Key]
	kept := s.details.googles[src.Key]
	parts := []string{src.Host}

	if known {
		parts = append(parts, loginParts(login, kept)...)
	}

	total, counted := s.deps.Lineup.Playlists(src.Key)
	if counted && (!known || !login.Anonymous()) {
		parts = append(parts, format.Plural(total, playlistWord))
	}

	shown := card.Card{
		Status: s.statusOf(src), Name: src.Name, Kind: src.KindName(),
		Details: format.Join(append(parts, src.SearchWord())...), Stored: noCredentials(),
		Tool:    ytdlpParts(s.tools, &login),
		Buttons: []string{caption.TestCopy, editButtonCopy, box.RemoveCopy}, Focused: false,
	}

	if login.Google {
		shown.Buttons = []string{caption.TestCopy, caption.SignInCopy, editButtonCopy, box.RemoveCopy}
	}

	if kept {
		shown.Stored = s.stored(src)
	}

	return shown
}

// loginParts returns the parts of a YouTube card's details that say how a source signs in to the
// account.
//
// That is the sign-in's summary. For a Google account turned off whose client and token the source
// keeps, it is the browser cookies, if any, and the Google account off.
//
// Parameters:
//   - login: the sign-in.
//   - kept: whether the source keeps a Google account's client and token.
//
// Returns:
//   - []string: the parts of the card's details, such as cookies from Brave and Google account off.
func loginParts(login youtubelogin.Login, kept bool) []string {
	switch {
	case login.Google || !kept:
		return []string{login.Summary()}
	case login.Cookies != nil:
		return []string{login.Cookies.Summary(), googleOffCopy}
	default:
		return []string{googleOffCopy}
	}
}

// noCredentials returns what the card of a source without credentials names as their place.
//
// Returns:
//   - card.Part: the word none, dimmer than a place.
func noCredentials() card.Part {
	return card.Part{Text: noCredentialsCopy, Tone: theme.TextDim}
}

// signsIn reports whether enter on a source's card signs in to it.
//
// It does for a server that needs signing in again. It does for a YouTube source whose Google
// account is on and for a SoundCloud source, whose cards offer Sign in at all times.
//
// Parameters:
//   - src: the source.
//
// Returns:
//   - bool: whether enter signs in.
func (s *State) signsIn(src *sourcecard.Source) bool {
	switch src.Kind {
	case accounts.KindYouTube:
		return s.details.logins[src.Key].Google
	case accounts.KindSoundCloud:
		return true
	default:
		// A server offers Sign in while it needs signing in again.
	}

	return src.Status == source.StatusSignIn
}
