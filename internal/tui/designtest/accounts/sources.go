// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package accounts

import (
	"context"
	"fmt"
	"path/filepath"
	"sync"
	"time"

	"github.com/adrg/xdg"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/drivers"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/links"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/settings"
)

// SourceAdmin is a source admin that records what it is asked and answers from memory.
type SourceAdmin struct {
	// AccountsErr fails Accounts when set.
	AccountsErr error
	// BackendErr fails Backend when set.
	BackendErr error
	// FoldersErr fails Folders when set.
	FoldersErr error
	// SearchErr fails SetInSearch when set.
	SearchErr error
	// RemoveErr fails Remove when set.
	RemoveErr error
	// Setting is what Backend returns.
	Setting string
	// Listed are what Accounts returns.
	Listed []accounts.Account
	// Music are what Folders returns.
	Music []string
	// Searched records each SetInSearch call as key=on, in order.
	Searched []string
	// Removed records the keys Remove was asked for, in order.
	Removed []string
}

// TestedServer is a server's searcher that answers tests with Err and counts them.
type TestedServer struct {
	// Err is what Check and Test return.
	Err error
	// Tests counts the calls to Test.
	Tests int
}

// SummarizingServer is a SoundCloud source whose test reads its account's summary.
type SummarizingServer struct {
	TestedServer

	// Account is what Test reads of the account.
	Account source.Tested
	// Summaries counts the calls to Test.
	Summaries int
}

// SecretsKeeper is a secrets store that fails every check and every keep of a file with Err, and
// counts the calls.
type SecretsKeeper struct {
	// Err is what every call returns, such as a keyring that cannot be reached.
	Err error
	// checks counts the calls to CheckSecrets.
	checks int
	// keeps counts the calls to KeepSecretsFile.
	keeps int
	// mu guards the counts, since the calls run outside the update loop.
	mu sync.Mutex
}

// The Sources board's sources and what its cards show.
const (
	// JellyfinKey is the key of the Jellyfin server the Sources board lists.
	JellyfinKey = "jellyfin:2"
	// PlexKey is the key of the Plex server the Sources board lists.
	PlexKey = "plex:4"
	// YouTubeKey is the key of the YouTube source the YouTube card boards list.
	YouTubeKey = "youtube:5"
	// SoundCloudKey is the key of the SoundCloud source the SoundCloud card board lists.
	SoundCloudKey = "soundcloud:6"
	// LocalAlbums is the number of albums the boards show for the local files.
	LocalAlbums = 1046
	// JellyfinAlbums is the number of albums the Sources board shows for Jellyfin.
	JellyfinAlbums = 498
	// ServerAlbums is the number of albums the boards show for Navidrome.
	ServerAlbums = 2104
	// ScanPercent is how far the scan has come on the Sources board.
	ScanPercent = 62
	// YouTubePlaylists is the number of playlists the YouTube card board counts.
	YouTubePlaylists = 14
	// SoundCloudPlaylists is the number of playlists the SoundCloud card board counts.
	SoundCloudPlaylists = 6
	// boardJellyfinID is the ID of the Jellyfin server the Sources board lists.
	boardJellyfinID = 2
	// boardServerID is the ID of the Navidrome server the boards list.
	boardServerID = 3
	// boardPlexID is the ID of the Plex server the Sources board lists.
	boardPlexID = 4
	// boardYoutubeID is the ID of the YouTube source the YouTube card boards list.
	boardYoutubeID = 5
	// boardSoundcloudID is the ID of the SoundCloud source the SoundCloud card board lists.
	boardSoundcloudID = 6
)

// NewSourceAdmin returns a source admin that answers nothing and fails no call.
//
// Returns:
//   - *SourceAdmin: the admin.
func NewSourceAdmin() *SourceAdmin {
	return &SourceAdmin{
		AccountsErr: nil, BackendErr: nil, FoldersErr: nil, SearchErr: nil, RemoveErr: nil, Setting: "",
		Listed: nil, Music: nil, Searched: nil, Removed: nil,
	}
}

// BoardSourceAdmin returns a source admin that answers as the Sources board's details read. It has
// the servers' addresses and users, the OS keyring, and the music folders ~/Music and
// /mnt/nas/music.
//
// Returns:
//   - *SourceAdmin: the admin.
func BoardSourceAdmin() *SourceAdmin {
	admin := NewSourceAdmin()

	admin.Listed = SourcesAccounts()
	admin.Setting = secrets.BackendKeyring
	admin.Music = []string{filepath.Join(xdg.Home, "Music"), "/mnt/nas/music"}

	return admin
}

// SourcesAccounts returns the Jellyfin, Navidrome, and Plex servers the Sources board lists, each
// with its address and user.
//
// Returns:
//   - []accounts.Account: the accounts.
func SourcesAccounts() []accounts.Account {
	return []accounts.Account{
		boardAccount(boardJellyfinID, accounts.KindJellyfin, "Jellyfin", "https://jellyfin.home.lan", ""),
		boardAccount(boardServerID, accounts.KindSubsonic, "Navidrome", "https://music.home.lan", "navidrome"),
		boardAccount(boardPlexID, accounts.KindPlex, "Plex", "https://plex.home.lan:32400", ""),
	}
}

// YouTubeGoogleAccount returns the YouTube source of the YouTube card board, with Brave's cookies
// beside nick's Google account and its client and token.
//
// Returns:
//   - accounts.Account: the account.
func YouTubeGoogleAccount() accounts.Account {
	return youtubeAccount("cookies+google", googleFields())
}

// YouTubeGoogleOffAccount returns the YouTube source of the kept Google sign-in board, which has
// Brave's cookies and a Google account turned off whose client and token it keeps.
//
// Returns:
//   - accounts.Account: the account.
func YouTubeGoogleOffAccount() accounts.Account {
	return youtubeAccount("cookies", googleFields())
}

// YouTubeCookiesAccount returns the YouTube source of the Edit YouTube board, which has Brave's
// cookies alone, with no Google account kept.
//
// Returns:
//   - accounts.Account: the account.
func YouTubeCookiesAccount() accounts.Account {
	return youtubeAccount("cookies", nil)
}

// SoundCloudAccount returns the SoundCloud source of the SoundCloud card board, nick's account.
//
// Returns:
//   - accounts.Account: the account.
func SoundCloudAccount() accounts.Account {
	return boardAccount(boardSoundcloudID, accounts.KindSoundCloud, "SoundCloud", "https://soundcloud.com", "")
}

// Accounts returns the accounts, or AccountsErr.
//
// Returns:
//   - []accounts.Account: the accounts.
//   - error: AccountsErr.
func (f *SourceAdmin) Accounts(context.Context) ([]accounts.Account, error) {
	return f.Listed, f.AccountsErr
}

// Backend returns the setting, or BackendErr.
//
// Returns:
//   - string: the secrets.backend setting.
//   - error: BackendErr.
func (f *SourceAdmin) Backend(context.Context) (string, error) {
	return f.Setting, f.BackendErr
}

// Folders returns the music folders, or FoldersErr.
//
// Returns:
//   - []string: the folders.
//   - error: FoldersErr.
func (f *SourceAdmin) Folders(context.Context) ([]string, error) {
	return f.Music, f.FoldersErr
}

// MethodOf returns the sign-in method an account signs in with.
//
// Parameters:
//   - acct: the account.
//
// Returns:
//   - string: the method, or "" for a kind that does not tell its methods apart.
func (*SourceAdmin) MethodOf(acct *accounts.Account) string {
	signer, ok := drivers.Kinds(new(drivers.Config))[acct.Kind]
	if !ok {
		return ""
	}

	return signer.MethodOf(acct)
}

// Remove records the key and returns RemoveErr.
//
// Parameters:
//   - key: the key of the source.
//
// Returns:
//   - error: RemoveErr.
func (f *SourceAdmin) Remove(_ context.Context, key string) error {
	f.Removed = append(f.Removed, key)

	return f.RemoveErr
}

// SetInSearch records the change and returns SearchErr.
//
// Parameters:
//   - key: the key of the source.
//   - on: whether the source goes in search.
//
// Returns:
//   - error: SearchErr.
func (f *SourceAdmin) SetInSearch(_ context.Context, key string, on bool) error {
	f.Searched = append(f.Searched, fmt.Sprintf("%s=%t", key, on))

	return f.SearchErr
}

// Check returns Err, as the server's check when gofi starts.
//
// Returns:
//   - error: Err.
func (s *TestedServer) Check(context.Context) error {
	return s.Err
}

// Search finds nothing.
//
// Returns:
//   - catalog.Results: no matches.
//   - error: nil.
func (s *TestedServer) Search(context.Context, string, catalog.Kind, int) (catalog.Results, error) {
	return catalog.Results{Artists: nil, Albums: nil, Tracks: nil, Playlists: nil}, nil
}

// Test counts the test and returns Err.
//
// Returns:
//   - source.Tested: the zero Tested.
//   - error: Err.
func (s *TestedServer) Test(context.Context) (source.Tested, error) {
	s.Tests++

	return source.Tested{Limits: nil, User: "", Playlists: 0, Counted: false}, s.Err
}

// Test returns what the test read of the account, or the test's failure.
//
// Returns:
//   - source.Tested: Account.
//   - error: Err.
func (s *SummarizingServer) Test(context.Context) (source.Tested, error) {
	s.Summaries++

	return s.Account, s.Err
}

// Calls returns how many times the store was checked and asked to keep a file.
//
// Returns:
//   - checks: the calls to CheckSecrets.
//   - keeps: the calls to KeepSecretsFile.
//
//nolint:nonamedreturns // Same-type returns need names.
func (k *SecretsKeeper) Calls() (checks, keeps int) {
	k.mu.Lock()
	defer k.mu.Unlock()

	return k.checks, k.keeps
}

// CheckSecrets counts the call and returns Err.
//
// Returns:
//   - error: Err.
func (k *SecretsKeeper) CheckSecrets(context.Context) error {
	k.mu.Lock()
	defer k.mu.Unlock()

	k.checks++

	return k.Err
}

// KeepSecretsFile counts the call and returns Err.
//
// Returns:
//   - error: Err.
func (k *SecretsKeeper) KeepSecretsFile(context.Context, secrets.Asker) error {
	k.mu.Lock()
	defer k.mu.Unlock()

	k.keeps++

	return k.Err
}

// boardAccount returns one source the boards list, under the board's user.
//
// Parameters:
//   - id: the account's ID.
//   - kind: its kind.
//   - name: its name.
//   - rawURL: its address.
//   - server: the software it names in its key, or "" to use its kind.
//
// Returns:
//   - accounts.Account: the account.
func boardAccount(id int64, kind, name, rawURL, server string) accounts.Account {
	return accounts.Account{
		Added: time.Time{}, Kind: kind, Name: name, URL: rawURL, User: settings.BoardUser, Server: server, Extra: nil,
		Fields: nil, ID: id, Revision: 0, LibraryRevision: 0, InSearch: true,
	}
}

// googleFields returns the credential fields of a Google account, which a YouTube source keeps in
// the secrets store.
//
// Returns:
//   - []string: the fields.
func googleFields() []string {
	return []string{signin.FieldClientID, signin.FieldClientSecret, signin.FieldRefreshToken}
}

// youtubeAccount returns the YouTube source the YouTube boards list, reading Brave's cookies.
//
// Parameters:
//   - mode: the ways the source signs in.
//   - fields: the credential fields it keeps, or none.
//
// Returns:
//   - accounts.Account: the account.
func youtubeAccount(mode string, fields []string) accounts.Account {
	acct := boardAccount(boardYoutubeID, accounts.KindYouTube, "YouTube", links.Home, "")

	acct.Extra = map[string]string{"mode": mode, "browser": "brave"}
	acct.Fields = fields

	return acct
}
