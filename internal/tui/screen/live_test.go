// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package screen_test

import (
	"context"
	"slices"
	"testing"
	"testing/synctest"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/changes"
	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/assembly"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	accountstest "github.com/nicholas-fedor/gofi/internal/tui/designtest/accounts"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/rig"
	settingstest "github.com/nicholas-fedor/gofi/internal/tui/designtest/settings"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
	"github.com/nicholas-fedor/gofi/internal/tui/screen/live"
)

// notInSearchWord is how a card says a search of every source leaves its source out.
const notInSearchWord = "not in search"

// fullTestModel builds the TUI over no sources in a theme of the dark appearance, at the 120x36
// board's size, showing the Queue board's queue.
//
// It is called inside a synctest bubble.
//
// Parameters:
//   - t: the test.
//   - family: the theme family, such as "gofi" or "nord".
//
// Returns:
//   - *rig.Rig: the rig.
func fullTestModel(t *testing.T, family string) *rig.Rig {
	t.Helper()

	r := rig.New(t, &rig.Config{
		Settings: map[string]string{settings.ThemeKey: family}, Options: nil, Sources: []source.Connection{},
	})
	r.Size(37, 12)
	r.Send(live.StateMsg(designtest.State()))
	r.Size(120, 36)
	r.Send(live.StateMsg(designtest.QueueState()))

	return r
}

// withAdmin returns the change to the options that hands the Sources view an admin, which lists the
// accounts and names where credentials are kept.
//
// Parameters:
//   - admin: the admin.
//
// Returns:
//   - func(*assembly.Options): the change.
func withAdmin(admin *accountstest.SourceAdmin) func(opts *assembly.Options) {
	return func(opts *assembly.Options) { opts.Accounts, opts.Backend = admin, admin }
}

// TestSettingsChanged covers the TUI following the settings.
//
// A theme the screen does not show repaints the whole TUI, and the one it shows changes nothing.
// While the Settings view previews a theme, the preview stays, with the new theme the one esc puts
// back.
//
// A TUI that starts in Nord shows the frame the repaint must draw. The Settings view's theme picker
// shows the theme stored in the settings.
func TestSettingsChanged(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r, nord := fullTestModel(t, "gofi"), fullTestModel(t, "nord")
		gofiDark := ground(t, r)
		require.NotEqual(t, ground(t, nord), gofiDark)

		assert.Nil(t, r.Update(live.SettingsMsg{Pick: theme.Pick{Name: "nord", Mode: theme.ModeDark}}))
		assert.Equal(t, nord.Rows(), r.Rows(), "the whole TUI repaints")

		r.Send(live.SettingsMsg{Pick: theme.Pick{Name: "nord", Mode: theme.ModeDark}})
		assert.Equal(t, nord.Rows(), r.Rows(), "the theme on screen stays")

		r.Press(",", "down")

		preview := ground(t, r)
		require.NotEqual(t, ground(t, nord), preview)

		r.Send(live.SettingsMsg{Pick: theme.Pick{Name: "gofi", Mode: theme.ModeDark}})
		assert.Equal(t, preview, ground(t, r), "the preview stays")
		assert.Contains(t, r.Frame(), "gofi Dark ▾", "the theme picker holds the new theme")

		r.Press("esc")
		assert.Equal(t, gofiDark, ground(t, r), "esc puts back the theme the settings hold")
	})
}

// TestThemesReadKeepTheSettingsFitted covers a theme the themes directory gives once a change of
// the settings names it.
//
// The Settings view offers it, and its theme list is still fitted to the main panel. The cursor
// scrolls the list as it scrolls the list of a TUI that read nothing.
func TestThemesReadKeepTheSettingsFitted(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		dusk := settingstest.BuiltinThemes(t)[0]
		dusk.ID, dusk.Name = "dusk", "Dusk"
		keeper := &settingstest.ThemeFiles{Loaded: []*theme.Theme{dusk}}

		r := rig.New(t, &rig.Config{
			Settings: nil, Options: func(opts *assembly.Options) { opts.ThemeFiles = keeper }, Sources: nil,
		})
		r.Size(120, 36)
		r.Press(",")
		r.Send(live.SettingsMsg{Pick: theme.Pick{Name: "dusk", Mode: theme.ModeDark}})
		require.Contains(t, r.Frame(), "Dusk ▾", "the Settings view offers the theme read")

		plain := rig.New(t, &rig.Config{Settings: nil, Options: nil, Sources: nil})
		plain.Size(120, 36)
		plain.Press(",")

		downs := []string{"down", "down", "down", "down", "down", "down", "down", "down", "down", "down"}
		r.Press(downs...)
		plain.Press(downs...)

		// The rows of the theme list, under its rule and above the next.
		const listTop, listEnd = 8, 18

		assert.Equal(t, plain.Lines()[listTop:listEnd], r.Lines()[listTop:listEnd])
	})
}

// TestSettingsChangedOverTheFirstRun covers a change while the first run previews a theme.
//
// The preview stays, and the new theme is the one Skip puts back.
//
// A TUI that starts in the dark Nord theme shows the ground Skip puts back.
func TestSettingsChangedOverTheFirstRun(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := rig.New(t, &rig.Config{
			Settings: map[string]string{settings.FirstRunKey: "true"}, Options: nil, Sources: nil,
		})
		r.Size(120, 36)
		require.Contains(t, r.Frame(), "Skip", "the first run shows")

		shown := ground(t, r)

		r.Update(live.SettingsMsg{Pick: theme.Pick{Name: "nord", Mode: theme.ModeDark}})
		assert.Equal(t, shown, ground(t, r))

		r.Press("esc")

		nord := rig.New(t, &rig.Config{
			Settings: map[string]string{settings.ThemeKey: "nord"}, Options: nil, Sources: nil,
		})
		nord.Size(120, 36)
		assert.Equal(t, ground(t, nord), ground(t, r), "Skip puts back the theme the settings hold")
	})
}

// TestSettingsChangedReadsSources covers the Sources view, while it is the open tab, reading its
// details again after a change, since they show the music folders.
//
// The music folders change in the settings before the TUI receives the change. The Local card
// shows the new folder only once the view reads its details again.
func TestSettingsChangedReadsSources(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := rig.New(t, &rig.Config{Settings: nil, Options: withAdmin(accountstest.NewSourceAdmin()), Sources: nil})
		r.Size(120, 36)
		r.Press(panelview.TabSources.Key())
		require.NotContains(t, r.Frame(), "/music")

		_, err := r.Session.Settings.SetAll(t.Context(), map[string][]string{settings.LocalPathsKey: {"/music"}})
		require.NoError(t, err)

		cmd := r.Update(live.SettingsMsg{Pick: theme.Pick{Name: "gofi", Mode: theme.ModeDark}})
		require.NotNil(t, cmd)

		r.Run(cmd)
		assert.Contains(t, r.Frame(), "/music", "the view reads its details again")
	})
}

// TestRadioReload covers the Radio view listing the stations again after a gofi radio command
// changed them, once it has listed them, and leaving the list to its first opening otherwise.
//
// The stations library gains a station after the view listed them, which shows once the view lists
// them again.
func TestRadioReload(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := fullTestModel(t, "gofi")

		assert.Nil(t, r.Update(ask.ChangedMsg{Kind: changes.KindStations}),
			"a Radio view that never listed its stations lists them when it opens")

		r.Press(panelview.TabRadio.Key())

		_, err := stations.NewLibrary(r.Session.Store).AddStation(
			t.Context(), "FIP", "https://fip.example/stream.mp3", stations.Details{},
		)
		require.NoError(t, err)
		require.NotContains(t, r.Frame(), "FIP")

		cmd := r.Update(ask.ChangedMsg{Kind: changes.KindStations})
		require.NotNil(t, cmd)

		r.Run(cmd)
		assert.Contains(t, r.Frame(), "FIP", "the view lists the stations again")
	})
}

// TestLocalSearchInModel covers the TUI following search.local after a change made elsewhere, such
// as through gofi config set.
//
// The music folders leave search and join it again. The search's members and the Local card on the
// Sources view show that at once. The server's place in search stays as it was.
//
// A search of every source tells the members, since each source's searcher records whether it was
// asked.
func TestLocalSearchInModel(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		admin := accountstest.NewSourceAdmin()
		admin.Setting, admin.Music = secrets.BackendKeyring, []string{"/music"}

		searcher := func() *library.Searcher {
			return &library.Searcher{Reply: library.AnswerWith(0, catalog.Results{}, nil)}
		}
		local, server := searcher(), searcher()

		srcs := rig.Over(rig.ListingBrowser(source.LocalKey, 2, 2), rig.ListingBrowser(designtest.ServerKey, 3, 3))
		srcs[0].Searcher, srcs[0].Status = local, source.StatusConnected
		srcs[1].Key, srcs[1].Name, srcs[1].Kind, srcs[1].Label = designtest.ServerKey, "Navidrome", accounts.KindSubsonic, "Subsonic"
		srcs[1].Searcher = server

		r := rig.New(t, &rig.Config{
			Settings: nil, Options: withAdmin(admin), Sources: srcs,
		})
		r.Size(120, 36)

		// searched searches every source, reports whether the local files and the server were
		// asked, and goes back to the Sources view.
		searched := func() (bool, bool) {
			t.Helper()

			localBefore, _ := local.Asked()
			serverBefore, _ := server.Asked()

			r.Press("/", "a")

			localAfter, _ := local.Asked()
			serverAfter, _ := server.Asked()

			r.Press("esc", panelview.TabSources.Key())

			return len(localAfter) > len(localBefore), len(serverAfter) > len(serverBefore)
		}

		r.Press(panelview.TabSources.Key())
		require.NotContains(t, r.Frame(), notInSearchWord)

		assert.Nil(t, r.Update(ask.LocalSearchMsg{On: false}))
		assert.Contains(t, r.Frame(), notInSearchWord, "the Local card says so")

		localAsked, serverAsked := searched()
		assert.False(t, localAsked, "the search leaves the music folders out")
		assert.True(t, serverAsked, "the server stays in search")

		before := r.Rows()
		r.Send(ask.LocalSearchMsg{On: false})
		assert.Equal(t, before, r.Rows(), "the same value changes nothing")

		r.Send(ask.LocalSearchMsg{On: true})
		assert.NotContains(t, r.Frame(), notInSearchWord)

		localAsked, _ = searched()
		assert.True(t, localAsked, "the music folders join search again")
	})
}

// TestNewFollowsRegistry covers a TUI that follows the source registry.
//
// A source added through the running gofi, such as by gofi source add, shows without a restart. A
// removed active source makes the next one active and lists it with every album. An artist of the
// removed source filters nothing.
//
// The local files list Air's albums once the TUI shows the artist. The added server's browser
// records the query its first page asks with.
func TestNewFollowsRegistry(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		files := rig.ListingBrowser(source.LocalKey, 3, 3)
		files.ByArtist = map[string][]catalog.Album{"Air": library.AlbumListing(source.LocalKey, 2)}

		r := rig.New(t, &rig.Config{Settings: nil, Options: nil, Sources: rig.Over(files)})
		r.Size(120, 36)

		den := rig.ListingBrowser("subsonic:9", 2, 2)
		r.Put(&source.Connection{
			Browser: den, Key: "subsonic:9", Name: "Den", Kind: "subsonic", Label: "Subsonic",
			Status: source.StatusUnchecked, InSearch: true,
		})
		assert.Contains(t, r.Frame(), "Den", "a source added elsewhere shows")

		r.Send(panelview.OpenArtistMsg{Artist: catalog.Artist{Ref: "Air", Name: "Air", Source: source.LocalKey}})
		require.Equal(t, "Air", files.Queries[len(files.Queries)-1].Artist)

		r.Remove(source.LocalKey)
		require.NotEmpty(t, den.Queries, "the new active source lists")
		assert.Empty(t, den.Queries[len(den.Queries)-1].Artist, "the removed source's artist filters nothing")
		assert.Contains(t, r.Lines()[fullTop], "source Den ▾", "the server is the active source")
	})
}

// TestListingChecksServers covers the check of a server the registry lists before any call told its
// status, which the TUI checks once and whose card in the Sources view reads connected.
func TestListingChecksServers(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := rig.New(t, &rig.Config{
			Settings: nil, Options: withAdmin(accountstest.NewSourceAdmin()),
			Sources: rig.Over(rig.ListingBrowser(source.LocalKey, 3, 3)),
		})
		r.Size(120, 36)

		checks := 0
		r.Put(&source.Connection{
			Browser: rig.ListingBrowser("subsonic:9", 2, 2), Key: "subsonic:9", Name: "Den", Kind: "subsonic",
			Label: "Subsonic", Status: source.StatusUnchecked, InSearch: true,
			Check: func(context.Context) error {
				checks++

				return nil
			},
		})

		assert.Equal(t, 1, checks, "the server is checked as it is listed")

		r.Press(panelview.TabSources.Key())
		assert.Contains(t, r.Frame(), "● connected")
		assert.NotContains(t, r.Frame(), "not checked")
		assert.Equal(t, 1, checks, "a server is checked once")
	})
}

// TestLiveSearchChange covers a source a gofi source command put in search reaching the Sources
// view, which marks the source as the lineup lists it.
//
// The same change takes the source out of search first, which the Local card tells.
func TestLiveSearchChange(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := rig.New(t, &rig.Config{
			Settings: nil, Options: withAdmin(accountstest.NewSourceAdmin()),
			Sources: rig.Over(rig.ListingBrowser(source.LocalKey, 3, 3)),
		})
		r.Size(120, 36)
		r.Press(panelview.TabSources.Key())

		r.Send(live.SearchMsg{Key: source.LocalKey, On: false})
		require.Contains(t, r.Frame(), notInSearchWord)

		r.Send(live.SearchMsg{Key: source.LocalKey, On: true})
		assert.NotContains(t, r.Frame(), notInSearchWord)
	})
}

// TestLiveMirrored covers a new copy of a music server's listings reaching the TUI. The server is
// listed again while it is the active source, which shows what the copy gained. A copy of another
// source's listings asks nothing.
func TestLiveMirrored(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		files, server := rig.ListingBrowser(source.LocalKey, 3, 3), rig.ListingBrowser("server:1", 4, 4)

		r := rig.New(t, &rig.Config{Settings: nil, Options: nil, Sources: rig.Over(files, server)})
		r.Size(120, 36)
		r.Press("]")

		before := len(server.Queries)

		r.Send(live.ListingsMsg{Key: "server:9"})
		assert.Len(t, server.Queries, before, "another source's copy lists nothing again")

		added := catalog.Album{Source: "server:1", Ref: "new", Title: "Just Copied", Artist: "Artist", Year: 2026}
		server.Listing = append([]catalog.Album{added}, server.Listing...)
		server.Total = 5

		r.Send(live.ListingsMsg{Key: "server:1"})
		assert.Greater(t, len(server.Queries), before)
		assert.Contains(t, r.Frame(), "Just Copied")
	})
}

// TestLiveArticles covers a change of the articles names sort without while the albums show. The
// active source alone is listed again, and its albums move to the new order.
func TestLiveArticles(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		files, server := rig.ListingBrowser(source.LocalKey, 3, 3), rig.ListingBrowser("server:1", 2, 2)

		r := rig.New(t, &rig.Config{Settings: nil, Options: nil, Sources: rig.Over(files, server)})
		r.Size(120, 36)

		first, second := "Anthology", "The Bends"

		server.Listing = []catalog.Album{
			{Source: "server:1", Ref: "anthology", Title: first, Artist: "Artist", Year: 2026},
			{Source: "server:1", Ref: "bends", Title: second, Artist: "Artist", Year: 2026},
		}

		r.Press("]")

		_, above := r.Cell(first)
		_, below := r.Cell(second)
		require.Less(t, above, below)

		filesBefore, before := len(files.Queries), len(server.Queries)

		slices.Reverse(server.Listing)

		r.Send(live.ListingsMsg{Key: ""})

		assert.Len(t, files.Queries, filesBefore)
		assert.Greater(t, len(server.Queries), before)

		_, below = r.Cell(first)
		_, above = r.Cell(second)
		assert.Less(t, above, below)
	})
}

// TestNotice covers a notification for the terminal. It shows once the terminal said that it lost
// focus, and not before that or while the terminal has focus.
func TestNotice(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := fullTestModel(t, "gofi")
		notice := live.NoticeMsg{Title: "Track 1 · Artist", Body: "Album · 2001"}
		shown := tea.SendNotification(tea.Notification{
			Title: "Track 1 · Artist", Body: "Album · 2001", OnlyWhenUnfocused: true,
		})()

		assert.NotContains(t, messages(r.Update(notice)), shown, "a terminal that told nothing")

		r.Send(tea.BlurMsg{})
		assert.Contains(t, messages(r.Update(notice)), shown)

		r.Send(tea.FocusMsg{})
		assert.NotContains(t, messages(r.Update(notice)), shown)
	})
}

// messages runs a command and returns the messages it delivers, with those of a batch.
//
// Parameters:
//   - cmd: the command, or nil.
//
// Returns:
//   - []tea.Msg: the messages.
func messages(cmd tea.Cmd) []tea.Msg {
	if cmd == nil {
		return nil
	}

	msg := cmd()

	batch, ok := msg.(tea.BatchMsg)
	if !ok {
		return []tea.Msg{msg}
	}

	var all []tea.Msg

	for _, each := range batch {
		all = append(all, messages(each)...)
	}

	return all
}
