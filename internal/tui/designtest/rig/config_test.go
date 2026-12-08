// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package rig

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/audio/ffmpeg"
	"github.com/nicholas-fedor/gofi/internal/desktop/platform"
	"github.com/nicholas-fedor/gofi/internal/library/availability"
	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/library/history"
	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/playback/queue/queuetest"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/store"
	"github.com/nicholas-fedor/gofi/internal/tui/assembly"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	accountstest "github.com/nicholas-fedor/gofi/internal/tui/designtest/accounts"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
	radiotest "github.com/nicholas-fedor/gofi/internal/tui/designtest/radio"
	designsettings "github.com/nicholas-fedor/gofi/internal/tui/designtest/settings"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/screen/live"
)

// TestNewOptions covers the settings and options a rig builds the TUI with:
//   - ui.mouse off leaves the mouse to the terminal.
//   - The window title names gofi while nothing plays.
//   - The keeper the options hand over reads the themes directory again for a theme the TUI does
//     not know.
func TestNewOptions(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		keeper := &designsettings.ThemeFiles{}

		r := New(t, &Config{
			Settings: map[string]string{"ui.mouse": "false"},
			Options:  func(opts *assembly.Options) { opts.ThemeFiles = keeper },
		})
		r.Size(37, 12)

		assert.Equal(t, tea.MouseModeNone, r.Screen().View().MouseMode)
		assert.Equal(t, "gofi", r.Screen().View().WindowTitle)

		r.Send(live.SettingsMsg{Pick: theme.Pick{Name: "unknown", Mode: theme.ModeDark}})
		assert.Equal(t, 1, keeper.Loads)
	})
}

// TestNewFavorites covers the favorites a rig gives the TUI.
//
// The sort menu offers Favorites only with a favorites library, and leaves it out without one.
func TestNewFavorites(t *testing.T) {
	t.Parallel()

	// tests lists whether the rig hands over a favorites library.
	tests := []struct {
		name      string
		favorites bool
	}{
		{name: "favorites", favorites: true},
		{name: "none", favorites: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				var favs *favorites.Library

				if tt.favorites {
					db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "favorites.db"), store.Options{Migrations: nil})
					require.NoError(t, err)
					t.Cleanup(func() { assert.NoError(t, db.Close()) })

					favs = favorites.NewLibrary(db, queuetest.Empty, favorites.NewStoreChecker(db, os.Stat))
				}

				r := New(t, &Config{Sources: Over(ListingBrowser(source.LocalKey, 10, 10)), Favorites: favs})
				r.Size(120, 36)
				r.Press("ctrl+o")

				assert.Equal(t, tt.favorites, strings.Contains(r.Frame(), "Favorites only"))
			})
		})
	}
}

// TestNewAccounts covers the accounts and the sign-in a rig gives the TUI.
//
// The Sources view reads a server's address and user from the accounts, and its add menu lists the
// kinds the sign-in declares.
func TestNewAccounts(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		srcs := Over(ListingBrowser(source.LocalKey, 10, 10), ListingBrowser(designtest.ServerKey, 10, 10))
		srcs[1].Key, srcs[1].Name, srcs[1].Kind = designtest.ServerKey, "Navidrome", accounts.KindSubsonic

		r := New(t, &Config{
			Sources: srcs, Accounts: accountstest.BoardSourceAdmin(), SignIn: &accountstest.Accounts{},
		})
		r.Size(120, 36)
		r.Press("7")

		assert.Contains(t, r.Frame(), "https://music.home.lan · nick")

		r.Press("n")
		assert.Contains(t, r.Frame(), "│ Navidrome / Subsonic │")
	})
}

// TestNewSecrets covers the secrets store a rig gives the TUI.
//
// A flow that keeps credentials checks it first. When the keyring is unavailable, the No keyring
// available dialog opens in the flow's place.
func TestNewSecrets(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		keeper := &accountstest.SecretsKeeper{Err: fmt.Errorf("open secrets: %w", secrets.ErrUnavailable)}

		r := New(t, &Config{
			Sources: Over(ListingBrowser(source.LocalKey, 10, 10)), Accounts: accountstest.NewSourceAdmin(),
			SignIn: &accountstest.Accounts{Jellyfin: accountstest.NewJellyfin(t)}, Secrets: keeper,
		})
		r.Size(120, 36)
		r.Press("7", "n", "enter")

		assert.Contains(t, r.Frame(), "No keyring available")

		checks, _ := keeper.Calls()
		assert.Equal(t, 1, checks)
	})
}

// TestNewLibrary covers the music library a rig gives the TUI.
//
// The first run's Welcome dialog counts ~/Music through it.
func TestNewLibrary(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		setup := &library.MusicSetup{Found: source.FileCount{Missing: nil, Files: 12}, Music: nil}

		r := New(t, &Config{
			Settings: map[string]string{settings.FirstRunKey: "true"}, Sources: Over(ListingBrowser(source.LocalKey, 0, 0)),
			Library: setup,
		})
		r.Start()
		r.Size(120, 36)

		counted, _ := setup.Counted()
		assert.Len(t, counted, 1, "the dialog counts its folder")
		assert.Contains(t, r.Frame(), "12 audio files")
	})
}

// TestNewThemes covers the themes a rig gives the TUI.
//
// The Import theme dialog opens from Settings › Appearance and reads the file it names through
// them.
func TestNewThemes(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		keeper := &designsettings.ThemeFiles{Imported: designsettings.ThemeImport(t)}

		r := New(t, &Config{Sources: Over(ListingBrowser(source.LocalKey, 10, 10)), Themes: keeper})
		r.Size(120, 36)
		r.Press(",")
		r.Click(r.Cell("Appearance"))
		r.Click(r.Cell("Import…"))
		r.Send(tea.PasteMsg{Content: designsettings.BoardThemeFile})
		r.Press("enter")

		assert.Contains(t, keeper.Reads, designsettings.BoardThemeFile)
	})
}

// TestNewYouTubeTools covers the sign-in's YouTube fake also checking yt-dlp for the YouTube
// dialogs.
//
// The Add YouTube dialog shows the version it reports.
func TestNewYouTubeTools(t *testing.T) {
	t.Parallel()

	// The fake Google listens on the network, which a bubble cannot wait on, so it starts out of it.
	youtube := accountstest.NewYouTube(t, new(accountstest.ServerConn(accountstest.YouTubeKey, "YouTube",
		accounts.KindYouTube)))

	synctest.Test(t, func(t *testing.T) {
		r := New(t, &Config{
			Sources: Over(ListingBrowser(source.LocalKey, 10, 10)), Accounts: accountstest.NewSourceAdmin(),
			SignIn: &accountstest.Accounts{YouTube: youtube},
		})
		r.Size(120, 36)
		r.Press("7", "n", "down", "down", "down", "down", "enter")

		assert.Contains(t, r.Frame(), "✓ yt-dlp 2026.08.19")
	})
}

// TestNewSettingsHooks covers what a rig gives the Settings view beyond the settings.
//
// The rig hands over these:
//   - the directories and the log level the Advanced section names.
//   - the platform, terminals and desktop check of the Desktop section.
//   - the links the Scrobbling section reads.
func TestNewSettingsHooks(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		boardDirs := designsettings.BoardDirs()
		log := zerolog.New(io.Discard).Level(zerolog.InfoLevel)

		r := New(t, &Config{
			Dirs: &boardDirs, Log: &log, Terminals: &designsettings.BoardTerminals{},
			Desktop: designsettings.BoardProbe, Scrobble: designsettings.NewScrobbler(designsettings.BoardLinks()),
			Platform: platform.Features{Integrations: true, Attach: true},
		})
		r.Size(120, 36)
		r.Press(",", "esc", "down", "down")
		assert.Contains(t, r.Frame(), "linked as "+designsettings.BoardUser)

		r.Press("down")
		assert.Contains(t, r.Frame(), "Track changes", "the platform has desktop integrations")
		assert.Contains(t, r.Frame(), "System default · Konsole")
		assert.Contains(t, r.Frame(), designsettings.BoardDesktop)

		r.Press("down")
		assert.Contains(t, r.Frame(), "~/.local/share/gofi")
		assert.Contains(t, r.Frame(), "Log level   info")
	})
}

// TestNewOwnLists covers gofi's own playlists and plays a rig gives the TUI.
//
// The Playlists view lists Recently played with the plays kept and the user's playlist after it,
// and leaves both out without them.
func TestNewOwnLists(t *testing.T) {
	t.Parallel()

	// tests lists whether the rig hands over the playlists library and the log.
	tests := []struct {
		name string
		own  bool
	}{
		{name: "own lists", own: true},
		{name: "none", own: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				cfg := &Config{Sources: Over(ListingBrowser(source.LocalKey, 10, 10))}

				if tt.own {
					db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "lists.db"), store.Options{Migrations: nil})
					require.NoError(t, err)
					t.Cleanup(func() { assert.NoError(t, db.Close()) })

					cfg.Playlists, cfg.History = playlists.NewLibrary(db, queuetest.Empty, availability.New(db, os.Stat)), history.NewLog(db)

					_, err = cfg.Playlists.Create(t.Context(), "Late Night")
					require.NoError(t, err)

					item := queue.Item{Source: source.LocalKey, Ref: "/music/a.flac", Title: "A", Duration: time.Minute}
					require.NoError(t, cfg.History.Record(t.Context(), &history.Heard{Started: time.Now(), Item: item}))
				}

				r := New(t, cfg)
				r.Size(120, 36)
				r.Press("4")

				frame := r.Frame()
				assert.Equal(t, tt.own, strings.Contains(frame, "Late Night"))
				assert.Equal(t, tt.own, regexp.MustCompile(`Recently played +gofi +1 `).MatchString(frame))
			})
		})
	}
}

// TestNewDirectory covers the radio directory a rig gives the TUI.
//
// Browse lists the stations a search of it finds, and lists none without one.
func TestNewDirectory(t *testing.T) {
	t.Parallel()

	// tests lists whether the rig hands over a directory.
	tests := []struct {
		name      string
		directory bool
	}{
		{name: "directory", directory: true},
		{name: "none", directory: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				cfg := &Config{Sources: Over(ListingBrowser(source.LocalKey, 10, 10))}
				if tt.directory {
					cfg.Directory = radiotest.NewDirectory(radiotest.BrowseStations())
				}

				r := New(t, cfg)
				r.Size(120, 36)
				r.Press("6", "b")

				assert.Equal(t, tt.directory, strings.Contains(r.Frame(), "NTS Radio 1"))
			})
		})
	}
}

// TestNewFFmpeg covers the ffmpeg a rig gives the TUI, which the Radio view says decodes an AAC
// station, and the station needing ffmpeg without it.
func TestNewFFmpeg(t *testing.T) {
	t.Parallel()

	// tests lists the ffmpeg the rig hands over and the decoder the station shows.
	tests := []struct {
		ff      *ffmpeg.Decoder
		name    string
		decoder string
	}{
		{name: "ffmpeg", ff: radiotest.BoardFFmpeg(), decoder: "▸ ffmpeg"},
		{name: "none", ff: nil, decoder: "× needs ffmpeg"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				r := New(t, &Config{Sources: Over(ListingBrowser(source.LocalKey, 10, 10)), FFmpeg: tt.ff})
				_, err := stations.NewLibrary(r.Session.Store).AddStation(t.Context(), "KEXP 90.3",
					"https://radio.example/kexp", stations.Details{Codec: "AAC"})
				require.NoError(t, err)

				r.Size(120, 36)
				r.Press("6")

				assert.Contains(t, r.Frame(), tt.decoder)
			})
		})
	}
}

// TestNewSession covers a rig over a session the test opened.
//
// The TUI keeps its settings in that session, and the rig leaves the session open for the test to
// close.
func TestNewSession(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		sess, err := session.Open(t.Context(), t.TempDir())
		require.NoError(t, err)

		r := New(t, &Config{Session: sess, Settings: map[string]string{settings.MouseKey: "false"}})
		r.Size(120, 36)

		assert.Same(t, sess, r.Session)

		ui, err := sess.Settings.Interface(t.Context())
		require.NoError(t, err)
		assert.False(t, ui.Mouse)
		assert.NoError(t, sess.Close())
	})
}
