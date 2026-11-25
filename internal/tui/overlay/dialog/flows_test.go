// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package dialog_test

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/plex/tv"
	"github.com/nicholas-fedor/gofi/internal/source/subsonic/api"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/browsers"
	youtubelogin "github.com/nicholas-fedor/gofi/internal/source/youtube/login"
	"github.com/nicholas-fedor/gofi/internal/tui/assembly"
	"github.com/nicholas-fedor/gofi/internal/tui/assembly/mocks"
	"github.com/nicholas-fedor/gofi/internal/tui/components/box"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	accountstest "github.com/nicholas-fedor/gofi/internal/tui/designtest/accounts"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
	radiotest "github.com/nicholas-fedor/gofi/internal/tui/designtest/radio"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/rig"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog"
	accountdialog "github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/account"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/account/kind"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/account/youtube"
	keyringdialog "github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/keyring"
	signindialog "github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/signin"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/status"
	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// flowRig is the whole TUI over the local files and a server named Zed, with fake adders.
type flowRig struct {
	*rig.Rig

	// accts hands the sign-ins to the fake of each server's kind.
	accts *accountstest.Accounts
	// adder records the Subsonic servers added.
	adder *accountstest.Subsonic
	// setup counts, keeps and scans the music folders the first run picks.
	setup *mocks.MockMusicLibrary
	// stations records the stations added.
	stations *radiotest.Stations
	// admin answers the Sources view's reads and records its changes.
	admin *accountstest.SourceAdmin
	// log holds what the TUI logged.
	log *syncLog
}

// syncLog is a log that the TUI writes and the test reads, one at a time.
type syncLog struct {
	// text is what was logged.
	text strings.Builder
	// mu guards text.
	mu sync.Mutex
}

// flowOption changes the options a flow rig builds the TUI with, after the rig's own.
type flowOption func(fr *flowRig, opts *assembly.Options)

// fakeKeeper is a secrets store that answers checks with err.
type fakeKeeper struct {
	// err is what every check returns.
	err error
}

// What the flows show on the frame.
const (
	// sidebarWidth is how many cells wide the full layout's sidebar is, its border included.
	sidebarWidth = 24
	// subsonicTitle is the title of the Add Navidrome / Subsonic dialog.
	subsonicTitle = "Add Navidrome / Subsonic"
	// helpTitle is the title of the help overlay.
	helpTitle = "Keyboard shortcuts"
	// keyringTitle is the title of the No keyring available dialog.
	keyringTitle = "No keyring available"
	// welcomeTitle is the title of the first run's Welcome dialog.
	welcomeTitle = "Welcome to gofi"
	// cursor is the cursor a field in focus shows.
	cursor = "▏"
)

// errFake is a failure the fakes return.
var errFake = errors.New("fake failure")

// CheckSecrets returns the fake's error.
//
// Returns:
//   - error: err.
func (f *fakeKeeper) CheckSecrets(context.Context) error {
	return f.err
}

// KeepSecretsFile keeps nothing, since the tests never hand the terminal over.
//
// Returns:
//   - error: nil.
func (f *fakeKeeper) KeepSecretsFile(context.Context, secrets.Asker) error {
	return nil
}

// Write appends p to the log.
//
// Parameters:
//   - p: the bytes.
//
// Returns:
//   - int: how many bytes were written.
//   - error: nil.
func (l *syncLog) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()

	return l.text.Write(p)
}

// String returns what was logged.
//
// Returns:
//   - string: the log.
func (l *syncLog) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()

	return l.text.String()
}

// newFlowRig returns the whole TUI at 120x36 over the local files and a server named Zed, with fake
// adders and options applied.
//
// The sources more lists follow Zed. Its first run shows when welcome is set, over the local files
// alone. It is called inside a synctest bubble. A test whose TUI waits on a timer builds accts
// outside the bubble, since the fake Jellyfin and Plex servers listen on sockets. The bubble's clock
// then moves while they wait.
//
// Parameters:
//   - t: the test.
//   - accts: the fake sign-ins, or nil for fresh ones built inside the bubble.
//   - welcome: whether the first run shows.
//   - more: the sources listed after the local files and Zed.
//   - options: the changes to the options.
//
// Returns:
//   - *flowRig: the rig.
func newFlowRig(
	t *testing.T, accts *accountstest.Accounts, welcome bool, more []source.Connection, options ...flowOption,
) *flowRig {
	t.Helper()

	if accts == nil {
		accts = accountstest.NewAccounts(t)
	}

	fr := &flowRig{
		Rig: nil, accts: accts, adder: accts.Subsonic, setup: newSetup(t), stations: radiotest.NewStations(),
		admin: accountstest.NewSourceAdmin(), log: &syncLog{text: strings.Builder{}, mu: sync.Mutex{}},
	}

	srcs := []source.Connection{
		{
			Browser: rig.ListingBrowser(source.LocalKey, 0, 0), Key: source.LocalKey, Name: "Local",
			Kind: source.LocalKey, Status: source.StatusConnected, InSearch: true,
		},
		{
			Browser: rig.ListingBrowser("zed:9", 0, 0), Key: "zed:9", Name: "Zed",
			Kind: accounts.KindSubsonic, Label: "Subsonic", Status: source.StatusConnected, InSearch: true,
		},
	}

	firstRun := "false"
	if welcome {
		srcs, firstRun = srcs[:1], "true"
	}

	fr.adder.Conn = accountstest.ServerConn(accounts.KindSubsonic+":4", "Navidrome", accounts.KindSubsonic)

	fr.Rig = rig.New(t, &rig.Config{
		Settings: map[string]string{settings.FirstRunKey: firstRun},
		Options: func(opts *assembly.Options) {
			opts.Log = zerolog.New(fr.log)
			opts.Accounts, opts.Backend, opts.Library, opts.SignIn = fr.admin, fr.admin, fr.setup, fr.accts
			opts.Radio.Stations, opts.Radio.Listing = fr.stations, nil

			for _, option := range options {
				option(fr, opts)
			}
		},
		Sources: append(srcs, more...),
	})
	fr.Size(120, 36)

	return fr
}

// newSetup returns a music library that finds the first run board's 8,412 audio files in any
// folders.
//
// It keeps and scans every folder. It holds no music folders.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *mocks.MockMusicLibrary: the library, which records each call.
func newSetup(t *testing.T) *mocks.MockMusicLibrary {
	t.Helper()

	lib := mocks.NewMockMusicLibrary(t)
	lib.EXPECT().CountFiles(mock.Anything, mock.Anything).Return(source.FileCount{Missing: nil, Files: 8412}, nil).Maybe()
	lib.EXPECT().Folders(mock.Anything).Return(nil, nil).Maybe()
	lib.EXPECT().KeepFolders(mock.Anything, mock.Anything).Return(nil).Maybe()
	lib.EXPECT().Scan(mock.Anything).Return(source.ScanResult{}, nil).Maybe()

	return lib
}

// openFlow hands the TUI msg and delivers the asks its commands make until the frame changes.
//
// The asks include the secrets gate's. The frame changes once a dialog shows. The dialog's own
// calls are left unrun.
//
// Parameters:
//   - r: the rig.
//   - msg: the message that starts the flow, such as a key press.
//
// Returns:
//   - tea.Cmd: the commands left once the frame changed, such as the dialog's first call.
func openFlow(r *rig.Rig, msg tea.Msg) tea.Cmd {
	before := r.Frame()
	pending := []tea.Cmd{r.Update(msg)}

	for len(pending) > 0 && r.Frame() == before {
		next := pending[0]
		pending = pending[1:]

		if next == nil {
			continue
		}

		switch delivered := next().(type) {
		case tea.BatchMsg:
			pending = append(pending, delivered...)
		default:
			pending = append(pending, r.Update(delivered))
		}
	}

	return tea.Batch(pending...)
}

// sidebarSources returns the rows of the sidebar's sources as they show, with the mark of the
// active source.
//
// Parameters:
//   - r: the rig.
//
// Returns:
//   - []string: the rows, in order, with the spaces between their words folded to one.
func sidebarSources(r *rig.Rig) []string {
	var rows []string

	listing := false

	for _, line := range r.Lines() {
		cells := []rune(line)
		if len(cells) < sidebarWidth {
			continue
		}

		row := strings.Join(strings.Fields(string(cells[1:sidebarWidth-1])), " ")

		switch {
		case strings.Contains(row, "SOURCES"):
			listing = true
		case strings.Contains(row, "+ Add source"):
			return rows
		case listing:
			rows = append(rows, row)
		default:
			// A row above the sources.
		}
	}

	return rows
}

// gated returns the ask that delivers then once the secrets store is open.
//
// Parameters:
//   - then: the ask.
//
// Returns:
//   - ask.SecretsMsg: the gate's ask.
func gated(then tea.Msg) ask.SecretsMsg {
	return ask.SecretsMsg{Then: then, Err: nil}
}

// signInAsk returns the ask of a source's Sign in button, for a source whose card names no address,
// user or method.
//
// Parameters:
//   - kind: the source's kind.
//   - key: the source's key.
//   - name: the source's name.
//
// Returns:
//   - tea.Msg: the ask.
func signInAsk(kind, key, name string) tea.Msg {
	return ask.SignInSourceMsg{Kind: kind, Source: ask.Source{Key: key, Name: name, URL: "", User: "", Method: ""}}
}

// signInRig returns a flow rig whose TUI lists a Plex, a Jellyfin and a Subsonic server that need
// signing in.
//
// The Subsonic server's address and user show on its card, and each kind has fake sign-ins. The
// Sources view shows, with the details of its cards read.
//
// Parameters:
//   - t: the test.
//   - options: the changes to the options.
//
// Returns:
//   - *flowRig: the rig.
//   - *accountstest.Jellyfin: the Jellyfin sign-ins.
//   - *accountstest.Plex: the Plex sign-ins.
func signInRig(t *testing.T, options ...flowOption) (*flowRig, *accountstest.Jellyfin, *accountstest.Plex) {
	t.Helper()

	fr := newFlowRig(t, nil, false, []source.Connection{
		{Key: accountstest.PlexKey, Name: "Plex", Kind: accounts.KindPlex, Label: "Plex", Status: source.StatusSignIn},
		{Key: accountstest.JellyfinKey, Name: "Jellyfin", Kind: accounts.KindJellyfin, Label: "Jellyfin", Status: source.StatusSignIn},
		{Key: designtest.ServerKey, Name: "Navidrome", Kind: accounts.KindSubsonic, Label: "Subsonic", Status: source.StatusSignIn},
	}, options...)

	fr.admin.Listed = []accounts.Account{accountstest.SourcesAccounts()[1]}
	fr.Press(panelview.TabSources.Key())

	return fr, fr.accts.Jellyfin, fr.accts.Plex
}

// withoutSignIn builds a TUI with nothing to sign in with.
//
// Parameters:
//   - opts: the options.
func withoutSignIn(_ *flowRig, opts *assembly.Options) {
	opts.SignIn = nil
}

// withSettings returns the option that stores values in the settings the TUI starts with.
//
// Parameters:
//   - t: the test.
//   - values: the values by setting key.
//
// Returns:
//   - flowOption: the option.
func withSettings(t *testing.T, values map[string]string) flowOption {
	t.Helper()

	return func(_ *flowRig, opts *assembly.Options) {
		for key, value := range values {
			_, err := opts.Settings.Set(t.Context(), key, []string{value})
			require.NoError(t, err)
		}
	}
}

// withKeeper returns the option that has the TUI check the secrets store with keeper.
//
// Parameters:
//   - keeper: the secrets store.
//
// Returns:
//   - flowOption: the option.
func withKeeper(keeper *fakeKeeper) flowOption {
	return func(_ *flowRig, opts *assembly.Options) { opts.Secrets = keeper }
}

// TestFlowDialogKeys covers ctrl+c quitting while a dialog shows.
//
// It also covers a dialog not taking keys at the mini layout, which does not draw it. The dialog
// takes them again once the window grows.
func TestFlowDialogKeys(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		fr := newFlowRig(t, nil, false, nil)
		openFlow(fr.Rig, ask.AddSourceMsg{Kind: kind.Subsonic().Name})

		assert.Equal(t, tea.QuitMsg{}, fr.Pressed("ctrl+c"))

		fr.Size(37, 12)

		assert.Nil(t, fr.Update(fr.Key("x")))
		fr.Send(tea.PasteMsg{Content: "x"})

		fr.Size(120, 36)
		fr.Press("x", "tab")
		fr.Send(tea.PasteMsg{Content: "nick"})
		fr.Press("tab")
		fr.Send(tea.PasteMsg{Content: designtest.BoardPassword})
		fr.Press("enter")

		require.Len(t, fr.adder.Forms, 1)
		assert.Equal(t, "x", fr.adder.Forms[0].URL, "the dialog took the key")
	})
}

// TestWarnFailed covers the log of a failed add, sign-in or edit.
//
// A call its dialog stopped as it closed is not logged, and any other failure is.
func TestWarnFailed(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		fr := newFlowRig(t, nil, false, nil)

		fr.Send(ask.ServerAddedMsg{Err: context.Canceled, Albums: ask.NoCount})
		assert.NotContains(t, fr.log.String(), "could not add the source")

		fr.Send(ask.SourceEditedMsg{Err: errors.New("disk full")})
		assert.Contains(t, fr.log.String(), "could not edit the source")
	})
}

// TestAddSourceFlow covers adding a server through the add source flow.
//
// On the Sources view, n opens the add source menu. Its Navidrome / Subsonic entry opens the Add
// Navidrome / Subsonic dialog, which takes the keys the views bind. The added server joins the
// sources between the local files and Zed, with the album count its login gave. The dialog closes,
// and the password reaches only the adder.
func TestAddSourceFlow(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		fr := newFlowRig(t, nil, false, nil)
		fr.Press(panelview.TabSources.Key(), "n")
		require.Contains(t, fr.Frame(), "│ Navidrome / Subsonic │", "the menu opens")

		fr.Press("j", "enter")
		require.Contains(t, fr.Frame(), subsonicTitle)
		assert.NotContains(t, fr.Frame(), "│ Navidrome / Subsonic │", "the menu closes as the dialog opens")

		fr.Send(tea.PasteMsg{Content: "https://music.home.lan"})
		fr.Press("tab", "q", "?", "n")
		assert.NotContains(t, fr.Frame(), helpTitle, "the dialog takes the help key")

		fr.Press("tab")
		fr.Send(tea.PasteMsg{Content: designtest.BoardPassword})
		fr.Press("enter")

		assert.NotContains(t, fr.Frame(), subsonicTitle, "the add closed the dialog")
		require.Len(t, fr.adder.Forms, 1)
		assert.Equal(t, "q?n", fr.adder.Forms[0].User)
		assert.Equal(t, designtest.BoardPassword, fr.adder.Forms[0].Password.Reveal())

		assert.Equal(t, []string{"▎ ● Local 0", "● Navidrome 2,104", "● Zed"}, sidebarSources(fr.Rig))
		assert.NotContains(t, fr.log.String(), designtest.BoardPassword)
	})
}

// TestAddSourceFlowFails covers an add that fails.
//
// The failure is logged without the password and leaves the sources as they were. It also covers a
// server added after its dialog was canceled, which still joins the sources.
func TestAddSourceFlowFails(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		fr := newFlowRig(t, nil, false, nil)
		fr.adder.AddErr = fmt.Errorf("log in: %w", api.ErrBadCredentials)

		openFlow(fr.Rig, ask.AddSourceMsg{Kind: kind.Subsonic().Name})
		require.Contains(t, fr.Frame(), subsonicTitle)

		fr.Send(tea.PasteMsg{Content: "https://music.home.lan"})
		fr.Press("tab")
		fr.Send(tea.PasteMsg{Content: "nick"})
		fr.Press("tab")
		fr.Send(tea.PasteMsg{Content: designtest.BoardPassword})
		fr.Press("enter")
		assert.Contains(t, fr.Frame(), "× Wrong username or password")
		assert.Len(t, sidebarSources(fr.Rig), 2)
		assert.Contains(t, fr.log.String(), "could not add the source")
		assert.NotContains(t, fr.log.String(), designtest.BoardPassword)

		fr.Press("esc")
		assert.NotContains(t, fr.Frame(), subsonicTitle)

		fr.Send(ask.ServerAddedMsg{Err: nil, Conn: fr.adder.Conn, Albums: api.TotalUnknown, Gen: 1})
		assert.Equal(t, []string{"▎ ● Local 0", "● Navidrome", "● Zed"}, sidebarSources(fr.Rig),
			"a server that counts nothing has no count yet")
	})
}

// TestOpenAddSourceWithoutAdder covers a TUI with nothing to sign in with opening no dialog.
func TestOpenAddSourceWithoutAdder(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		fr := newFlowRig(t, nil, false, nil, withoutSignIn)
		before := fr.Frame()

		openFlow(fr.Rig, ask.AddSourceMsg{Kind: kind.Subsonic().Name})
		assert.Equal(t, before, fr.Frame())
	})
}

// TestOpenJellyfin covers the Add Jellyfin dialog opening over the TUI's adder, and a TUI with
// nothing to add Jellyfin servers with opening nothing.
func TestOpenJellyfin(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		fr, _, _ := signInRig(t)

		openFlow(fr.Rig, ask.AddSourceMsg{Kind: kind.Jellyfin().Name})
		assert.Contains(t, fr.Frame(), "╭─ Add Jellyfin")

		without, _, _ := signInRig(t, withoutSignIn)
		before := without.Frame()

		openFlow(without.Rig, ask.AddSourceMsg{Kind: kind.Jellyfin().Name})
		assert.Equal(t, before, without.Frame())
	})
}

// TestOpenPlex covers the Link Plex dialog opening over the TUI's linker and asking plex.tv for a
// code as it opens, and a TUI with nothing to link Plex servers with opening nothing.
func TestOpenPlex(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		fr, _, _ := signInRig(t)

		assert.NotNil(t, openFlow(fr.Rig, ask.AddSourceMsg{Kind: kind.Plex().Name}),
			"Link Plex asks for a code as it opens")
		assert.Contains(t, fr.Frame(), "╭─ Link Plex")

		without, _, _ := signInRig(t, withoutSignIn)
		before := without.Frame()

		assert.Nil(t, openFlow(without.Rig, ask.AddSourceMsg{Kind: kind.Plex().Name}))
		assert.Equal(t, before, without.Frame())
	})
}

// TestWithSecretsOpensFlows covers each flow that keeps credentials opening once the secrets
// store opened, and at once for a TUI with nothing to check the store with.
func TestWithSecretsOpensFlows(t *testing.T) {
	t.Parallel()

	// tests lists each flow's ask.
	tests := []struct {
		// then is the ask the gate delivers.
		then tea.Msg
		// name names the case.
		name string
		// title is the title of the dialog the flow opens.
		title string
	}{
		{name: "navidrome", then: ask.AddSourceMsg{Kind: kind.Subsonic().Name}, title: subsonicTitle},
		{name: "jellyfin", then: ask.AddSourceMsg{Kind: kind.Jellyfin().Name}, title: "Add Jellyfin"},
		{name: "plex", then: ask.AddSourceMsg{Kind: kind.Plex().Name}, title: "Link Plex"},
		{name: "sign in", then: signInAsk(accounts.KindSubsonic, "zed:9", "Zed"), title: "Sign in to Zed"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				fr := newFlowRig(t, nil, false, nil, withKeeper(&fakeKeeper{err: nil}))

				openFlow(fr.Rig, gated(tt.then))
				assert.Contains(t, fr.Frame(), "╭─ "+tt.title)

				direct := newFlowRig(t, nil, false, nil)
				openFlow(direct.Rig, gated(tt.then))
				assert.Contains(t, direct.Frame(), "╭─ "+tt.title, "a TUI without a keeper opens it at once")
			})
		})
	}
}

// TestWithSecretsFails covers the failures of the secrets store before a flow opens.
//
// A keyring that cannot be reached opens the No keyring available dialog in the place of the flow
// that waits. Any other failure is logged and opens the flow to say why.
//
// A retry checks the keyring again, and while it stays out of reach the dialog opens again with the
// retry picked. Once the keyring answers, Continue on the retry opens the flow the dialog waits
// for. A skip opens nothing.
func TestWithSecretsFails(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		jellyfin := ask.AddSourceMsg{Kind: kind.Jellyfin().Name}
		keeper := &fakeKeeper{err: fmt.Errorf("open secrets: %w", secrets.ErrUnavailable)}

		fr := newFlowRig(t, nil, false, nil, withKeeper(keeper))
		fr.Send(gated(jellyfin))

		require.Contains(t, fr.Frame(), keyringTitle)
		assert.Contains(t, fr.Frame(), "× "+keyringdialog.WordsFor(runtime.GOOS).Status)
		assert.Contains(t, fr.Frame(), "● Encrypted file")

		fr.Send(keyringdialog.PickedMsg[tea.Msg]{Flow: jellyfin, Choice: keyringdialog.RetryControl})

		require.Contains(t, fr.Frame(), keyringTitle)
		assert.Contains(t, fr.Frame(), "● Unlock a keyring, then retry")

		keeper.err = nil
		fr.Press("enter")
		assert.NotContains(t, fr.Frame(), keyringTitle)
		assert.Contains(t, fr.Frame(), "╭─ Add Jellyfin", "the dialog waits for the Jellyfin flow")

		fr.Press("esc")
		before := fr.Frame()
		fr.Send(keyringdialog.PickedMsg[tea.Msg]{Flow: jellyfin, Choice: keyringdialog.SkipControl})
		assert.Equal(t, before, fr.Frame())

		fr = newFlowRig(t, nil, false, nil, withKeeper(&fakeKeeper{err: errFake}))
		fr.Send(gated(jellyfin))
		assert.Contains(t, fr.Frame(), "╭─ Add Jellyfin")
		assert.Contains(t, fr.log.String(), "the secrets store did not open")
	})
}

// TestOpenSignIn covers signing in to a server again by its kind.
//
// Link Plex opens for Plex and asks plex.tv for a code as it opens. Quick Connect opens for
// Jellyfin. The password opens for Subsonic, with the address and user filled in. The local files
// and a key no source has open nothing.
func TestOpenSignIn(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		fr, _, plexLinker := signInRig(t)

		start := openFlow(fr.Rig, signInAsk(accounts.KindPlex, accountstest.PlexKey, "Plex"))
		require.NotNil(t, start, "Link Plex asks for a code as it opens")
		require.Contains(t, fr.Frame(), "╭─ Link Plex")

		fr.Update(start())
		assert.Contains(t, fr.Frame(), "Waiting for approval")
		assert.Equal(t, []string{"start"}, plexLinker.Calls)

		fr.Send(ask.AgainMsg{Key: accountstest.JellyfinKey})
		assert.Contains(t, fr.Frame(), "╭─ Sign in to Jellyfin")

		fr.Send(ask.AgainMsg{Key: designtest.ServerKey})
		assert.Contains(t, fr.Frame(), "╭─ Sign in to Navidrome")
		assert.Contains(t, fieldRow(t, fr.Rig, "Username"), "nick", "the user is filled in")
		assert.Contains(t, fieldRow(t, fr.Rig, "Password"), cursor, "the password has the focus")

		fr.Press("esc")
		before := fr.Frame()

		fr.Send(ask.AgainMsg{Key: source.LocalKey})
		assert.Equal(t, before, fr.Frame())

		fr.Send(ask.AgainMsg{Key: "nowhere:1"})
		assert.Equal(t, before, fr.Frame())
	})
}

// TestOpenFlowsWithout covers a TUI with nothing to sign in with opening no sign-in dialog.
func TestOpenFlowsWithout(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		fr, _, _ := signInRig(t, withoutSignIn)
		before := fr.Frame()
		server := accountstest.SourcesAccounts()[1]
		require.Equal(t, designtest.ServerKey, server.Key(), "the Navidrome card's account")

		for _, msg := range []tea.Msg{
			signInAsk(accounts.KindPlex, accountstest.PlexKey, "Plex"),
			signInAsk(accounts.KindJellyfin, accountstest.JellyfinKey, "Jellyfin"),
			ask.SignInSourceMsg{Kind: accounts.KindSubsonic, Source: ask.Source{
				Key: designtest.ServerKey, Name: "Navidrome", URL: server.URL, User: server.User,
				Method: fr.admin.MethodOf(&server),
			}},
		} {
			assert.Nil(t, openFlow(fr.Rig, msg))
		}

		assert.Equal(t, before, fr.Frame())
	})
}

// TestAddedServerTested covers a server added through a flow being tested at once, so its card
// shows whether it works rather than that it was not checked.
func TestAddedServerTested(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		fr, _, _ := signInRig(t)
		conn := accountstest.Served(t, &accounts.Account{ID: 8, Name: "Jellyfin", Kind: accounts.KindJellyfin}, nil, errFake)

		cmd := fr.Update(ask.ServerAddedMsg{Err: nil, Conn: conn, Owner: nil, Albums: ask.NoCount, Gen: 0, Relinked: false})
		assert.NotNil(t, cmd)
		assert.Contains(t, fr.Frame(), style.GlyphLoading+" checking")
	})
}

// fieldRow returns the row under a field's label on the frame, which shows the field's fill.
//
// Parameters:
//   - t: the test.
//   - r: the rig.
//   - label: the label.
//
// Returns:
//   - string: the row.
func fieldRow(t *testing.T, r *rig.Rig, label string) string {
	t.Helper()

	_, row := r.Cell("  " + label + " ")

	return r.Lines()[row+1]
}

// newFakeYouTube returns an adder that finds the boards' yt-dlp with Deno and adds the boards'
// YouTube source.
//
// It starts its sign-ins against a fresh fake Google.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *accountstest.YouTube: the adder.
func newFakeYouTube(t *testing.T) *accountstest.YouTube {
	t.Helper()

	return accountstest.NewYouTube(t, &source.Connection{
		Key: accountstest.YouTubeKey, Name: "YouTube", Kind: accounts.KindYouTube, Label: "YouTube",
		Host: "youtube.com", InSearch: true, Status: source.StatusUnchecked,
	})
}

// withYouTube returns the option that has adder answer the TUI's YouTube calls.
//
// The adder takes the sign-ins and the edits. It also answers the check of yt-dlp and the
// browsers.
//
// Parameters:
//   - adder: the adder.
//
// Returns:
//   - flowOption: the option.
func withYouTube(adder *accountstest.YouTube) flowOption {
	return func(fr *flowRig, opts *assembly.Options) {
		fr.accts.YouTube = adder
		opts.YouTube = assembly.YouTubeTools{Probe: adder.Probe, Browsers: adder.Browsers}
	}
}

// youtubeDeps returns the account dialog's dependencies over adder, with their calls run at once
// and the countdown counted by now.
//
// Parameters:
//   - t: the test.
//   - adder: the adder.
//   - now: the clock.
//
// Returns:
//   - accountdialog.Deps: the dependencies.
func youtubeDeps(t *testing.T, adder *accountstest.YouTube, now func() time.Time) accountdialog.Deps {
	t.Helper()

	accts := accountstest.NewAccounts(t)
	accts.YouTube = adder

	return accountdialog.Deps{
		Parent: t.Context(), Accounts: accts, Logins: nil, Listed: nil,
		Tools: &youtube.Tools{Probe: adder.Probe, Browsers: adder.Browsers}, Run: designtest.Run(t), Now: now,
	}
}

// landOpen runs the calls an account dialog starts as it opens and lands what they deliver.
//
// Parameters:
//   - t: the test.
//   - d: the dialog.
func landOpen(t *testing.T, d *accountdialog.Dialog) {
	t.Helper()

	cmd := d.Open()
	require.NotNil(t, cmd)

	msgs := []tea.Msg{cmd()}
	if batch, ok := msgs[0].(tea.BatchMsg); ok {
		msgs = msgs[:0]

		for _, each := range batch {
			if each != nil {
				msgs = append(msgs, each())
			}
		}
	}

	for _, msg := range msgs {
		_, _, ok := d.Land(msg)
		require.True(t, ok)
	}
}

// typeGoogleClient checks the Google account row of an Add YouTube dialog that opened on the
// Browser cookies row.
//
// It types the boards' client ID and secret into its fields, leaving the focus on the secret.
//
// Parameters:
//   - d: the dialog.
func typeGoogleClient(d *accountdialog.Dialog) {
	d.Key(keymap.NextFocus, "")
	d.Key(keymap.Space, " ")
	d.Key(keymap.NextFocus, "")
	d.Paste(accountstest.BoardClientID)
	d.Key(keymap.NextFocus, "")
	d.Paste(accountstest.BoardClientSecret)
}

// youtubeCodeBoard returns the Add YouTube dialog its Google code board shows.
//
// The code waits for approval with 29:41 left, and the focus is on Copy link. The dialog counts the
// code down by the clock from the time Google gave it. So the board's clock moves on to leave 29:41
// and half a second, which the countdown shows whole.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *accountdialog.Dialog: the dialog.
func youtubeCodeBoard(t *testing.T) *accountdialog.Dialog {
	t.Helper()

	adder := newFakeYouTube(t)
	adder.Hold = true

	at := library.BoardNow()
	d := accountdialog.New(youtubeDeps(t, adder, func() time.Time { return at }), kind.YouTube())
	typeGoogleClient(d)

	start, _ := d.Key(keymap.Enter, "")
	require.NotNil(t, start)

	_, _, ok := d.Land(start())
	require.True(t, ok)

	at = at.Add(accountstest.GoogleCodeLife - accountstest.BoardGoogleLeft - time.Second/2)
	require.Contains(t, drawnDialog(t, d), "expires in 29:41")

	t.Cleanup(d.Release)

	return d
}

// browserMenuBoard returns the Add YouTube dialog of the browser menu board.
//
// It gets there through the keys a user would give it. The Browser cookies row is checked with the
// browsers found, and the browser picker's menu is open.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *accountdialog.Dialog: the dialog.
func browserMenuBoard(t *testing.T) *accountdialog.Dialog {
	t.Helper()

	d := accountdialog.New(youtubeDeps(t, newFakeYouTube(t), library.BoardNow), kind.YouTube())
	landOpen(t, d)

	designtest.Keys(t, d, keymap.Space, keymap.NextFocus, keymap.Enter)

	t.Cleanup(d.Release)

	return d
}

// drawnDialog draws a dialog over the rows above the player at 120x36, and returns what it shows.
//
// Parameters:
//   - t: the test.
//   - d: the dialog.
//
// Returns:
//   - string: the text, one line per row.
func drawnDialog(t *testing.T, d box.Drawer) string {
	t.Helper()

	pal := designtest.Palette(t)
	area := dialog.Area(120, 36)
	cv := canvas.New(area.Width, area.Height, pal.Base)

	d.Draw(cv, &area, pal)

	return cv.Plain()
}

// youTubeMode returns the ways to reach the account a YouTube dialog's form shows checked, as its
// rows' check boxes draw them.
//
// Parameters:
//   - shown: the text the dialog shows, one line per row.
//
// Returns:
//   - youtubelogin.Mode: the ways, [youtubelogin.ModeNone] for neither.
func youTubeMode(shown string) youtubelogin.Mode {
	var login youtubelogin.Login

	for line := range strings.SplitSeq(shown, "\n") {
		checked := strings.Contains(line, style.GlyphChecked)

		switch {
		case strings.Contains(line, "Browser cookies") && checked:
			login.Cookies = &browsers.Cookies{Browser: "firefox", Profile: ""}
		case strings.Contains(line, "Google account") && checked:
			login.Google = true
		default:
			// Another line of the form.
		}
	}

	return login.Mode()
}

// TestYouTubeFitsCompact covers the dialog in the compact layout at 80x24, whose 15 rows are
// shorter than it.
//
// The dialog leaves out its blank rows first, as in a short area of the full layout. So the status
// line, every way, the fields and the buttons still show inside its borders. They do on the form
// and on the code step.
func TestYouTubeFitsCompact(t *testing.T) {
	t.Parallel()

	require.Equal(t, 22, dialog.Area(120, 28).Height)
	require.Equal(t, 15, dialog.Area(80, 24).Height)

	synctest.Test(t, func(t *testing.T) {
		fr := newFlowRig(t, nil, false, nil, withYouTube(newFakeYouTube(t)))
		fr.Size(80, 24)
		fr.Run(openFlow(fr.Rig, ask.AddSourceMsg{Kind: kind.YouTube().Name}))

		plain := fr.Frame()
		for _, text := range []string{
			"╭─ Add YouTube", "✓ yt-dlp", "Browser cookies", "Plays and lists Watch later and History.",
			"Google account", "Lists your playlists through the API.", signindialog.ClientIDCopy,
			"Cancel    Add source",
			"╰──────────────────────────────────────────────────────────────╯",
		} {
			assert.Contains(t, plain, text)
		}
	})

	pal := designtest.Palette(t)
	code := canvas.New(signindialog.CodeWidth, 10, pal.Base)
	box.DrawFitted(code, &layout.Rect{Col: 0, Row: 0, Width: signindialog.CodeWidth, Height: 10}, youtubeCodeBoard(t), pal)

	for _, text := range []string{"Go to", "GQVQ-JKEC", "Waiting for approval", signindialog.CopyLinkCopy, "╰──"} {
		assert.Contains(t, code.Plain(), text)
	}
}

// TestYouTubeMenuOverShortArea covers the menu of a dialog fitted to a short area.
//
// It hangs from the picker as the fitted box shows it and keeps to the area. The menu of a dialog
// whose picker row the area leaves out does not show.
func TestYouTubeMenuOverShortArea(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	d := browserMenuBoard(t)
	area := dialog.Area(120, 26)

	cv := canvas.New(120, 26, pal.Base)
	box.DrawFitted(cv, &area, d, pal)

	lines := strings.Split(cv.Plain(), "\n")
	rect, ok := box.Box(cv)
	require.True(t, ok)

	entry := -1

	for row, line := range lines {
		if strings.Contains(line, "│ Whale     │") {
			entry = row
		}
	}

	require.GreaterOrEqual(t, entry, 0, "the menu shows")
	assert.Less(t, entry, area.Row+area.Height)
	assert.GreaterOrEqual(t, rect.Height, 0)

	gone := canvas.New(120, 36, pal.Base)
	tall := dialog.Area(120, 36)
	d.DrawOver(gone, &tall, &layout.Rect{Col: 28, Row: 0, Width: box.FormWidth, Height: 3}, pal)
	assert.NotContains(t, gone.Plain(), "Whale")
}

// TestYouTubeKeyringFlow covers a Google account's add while no keyring answers.
//
// The No keyring available dialog opens in the dialog's place with the secrets file chosen, and
// keeps the form but the client secret. Once a keyring answers, its retry opens the dialog again on
// both rows. The dialog has the client ID it had, and the client secret is left to type again.
func TestYouTubeKeyringFlow(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		adder := newFakeYouTube(t)
		adder.StartErr = fmt.Errorf("open secrets: %w", secrets.ErrUnavailable)

		fr := newFlowRig(t, nil, false, nil, withYouTube(adder), withKeeper(&fakeKeeper{err: nil}))
		fr.Run(openFlow(fr.Rig, ask.AddSourceMsg{Kind: kind.YouTube().Name}))
		require.Contains(t, fr.Frame(), "╭─ Add YouTube")

		// Both rows checked, then the client typed into the Google account's fields.
		fr.Press("space", "tab", "tab", "tab", "space", "tab")
		fr.Send(tea.PasteMsg{Content: accountstest.BoardClientID})
		fr.Press("tab")
		fr.Send(tea.PasteMsg{Content: accountstest.BoardClientSecret})
		fr.Press("enter")

		require.Contains(t, fr.Frame(), keyringTitle, "the keyring dialog takes the dialog's place")
		assert.NotContains(t, fr.Frame(), "╭─ Add YouTube")
		assert.Contains(t, fr.Frame(), "● Encrypted file", "the secrets file is chosen")

		fr.Press("tab", "enter")

		shown := fr.Frame()
		require.Contains(t, shown, "╭─ Add YouTube")
		assert.Equal(t, youtubelogin.ModeBoth, youTubeMode(shown))
		assert.Contains(t, shown, accountstest.BoardClientID[:20], "the client ID it had")
		assert.Contains(t, shown, status.MissingCopy+signindialog.ClientSecretWhat)
	})
}

// TestYouTubeSignInFlow covers Sign in on a YouTube card of a Google account.
//
// The sign-in opens once the secrets store is open and asks Google for a code with the source's
// client. The approved sign-in puts the source built anew in the old one's place and tests it.
func TestYouTubeSignInFlow(t *testing.T) {
	t.Parallel()

	// The fake servers listen outside the bubble, so its clock moves while the sign-in polls Google.
	accts := accountstest.NewAccounts(t)

	synctest.Test(t, func(t *testing.T) {
		adder := newFakeYouTube(t)
		// The source is connected, so no sign-in toast waits out its timer in the run.
		first := &accountstest.TestedServer{Err: nil, Tests: 0}
		old := source.Connection{
			Key: accountstest.YouTubeKey, Name: "YouTube", Kind: accounts.KindYouTube, Label: "YouTube",
			Status: source.StatusConnected, InSearch: true, Searcher: first, Test: first.Test,
		}
		fr := newFlowRig(t, accts, false, []source.Connection{old}, withYouTube(adder))

		renewed := &accountstest.TestedServer{Err: nil, Tests: 0}
		adder.Source = source.Connection{
			Key: accountstest.YouTubeKey, Name: "YouTube", Kind: accounts.KindYouTube, Label: "YouTube",
			Status: source.StatusUnchecked, InSearch: true, Searcher: renewed, Test: renewed.Test,
		}

		cmd := openFlow(fr.Rig, ask.AgainMsg{Key: accountstest.YouTubeKey})
		require.Contains(t, fr.Frame(), "╭─ Sign in to YouTube", "Sign in opens the Google sign-in in the account dialog")

		fr.Run(cmd)

		assert.NotContains(t, fr.Frame(), "╭─ Sign in to YouTube", "the sign-in closed the dialog")
		assert.Equal(t, 1, renewed.Tests)
		assert.Equal(t, "again "+accountstest.YouTubeKey+"\nrelink "+accountstest.YouTubeKey, adder.Called())

		openCard(t, fr, "YouTube")
		fr.Press(keymap.Test)
		assert.Equal(t, 2, renewed.Tests, "the source built anew took the old one's place")
		assert.Zero(t, first.Tests)
	})
}

// youtubeSource returns the YouTube source of the boards with a status, as the sources list it.
//
// Parameters:
//   - status: the source's status.
//
// Returns:
//   - source.Connection: the source.
func youtubeSource(status source.Status) source.Connection {
	return source.Connection{
		Key: accountstest.YouTubeKey, Name: "YouTube", Kind: accounts.KindYouTube, Label: "YouTube", Status: status,
	}
}

// openCard opens the Sources view and moves the cursor to the card of the source with name.
//
// The cards show the details of the YouTube source of the Edit YouTube board. It reads Brave's
// cookies and keeps no Google account.
//
// Parameters:
//   - t: the test.
//   - fr: the rig.
//   - name: the source's name.
func openCard(t *testing.T, fr *flowRig, name string) {
	t.Helper()

	fr.admin.Listed = []accounts.Account{accountstest.YouTubeCookiesAccount()}
	fr.Press(panelview.TabSources.Key())

	for range len(sidebarSources(fr.Rig)) {
		if cursorCard(t, fr.Rig) == name {
			return
		}

		fr.Press("j")
	}

	require.Failf(t, "no card", "%s", name)
}

// cursorCard returns the name of the Sources view's card under the cursor, the one card whose
// border shows in another color than the others'.
//
// Parameters:
//   - t: the test.
//   - r: the rig.
//
// Returns:
//   - string: the card's name.
func cursorCard(t *testing.T, r *rig.Rig) string {
	t.Helper()

	lines, rows := r.Lines(), r.Rows()
	borders := map[string][]string{}

	for i, line := range lines {
		before, title, ok := strings.Cut(line, "│╭─ ")
		if !ok {
			continue
		}

		name, _, _ := strings.Cut(title, " ─")
		paint := designtest.CellStyle(t, rows[i], canvas.Width(before)+1)
		borders[paint] = append(borders[paint], name)
	}

	for _, names := range borders {
		if len(names) == 1 && len(borders) > 1 {
			return names[0]
		}
	}

	require.Failf(t, "no card under the cursor", "%v", borders)

	return ""
}

// TestReopenAccount covers the dialogs that open again once the secrets store opens:
//   - an edit of a YouTube source that was signing in to Google, with the source's own rows and the
//     Google account row checked.
//   - nothing for a source the sources do not list.
func TestReopenAccount(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		adder := newFakeYouTube(t)
		fr := newFlowRig(t, nil, false, []source.Connection{youtubeSource(source.StatusUnchecked)}, withYouTube(adder))
		openCard(t, fr, "YouTube")

		adder.StartErr = fmt.Errorf("open secrets: %w", secrets.ErrLocked)

		fr.Press("e")
		require.Contains(t, fr.Frame(), "╭─ Edit YouTube")

		// Tab moves from the Name field to the Google account row, which space checks. Then it moves
		// to the row's fields.
		fr.Press("tab", "tab", "tab", "tab", "space", "tab")
		fr.Send(tea.PasteMsg{Content: accountstest.BoardClientID})
		fr.Press("tab")
		fr.Send(tea.PasteMsg{Content: accountstest.BoardClientSecret})

		typed := fieldRow(t, fr.Rig, "Client secret")

		start := fr.Update(fr.Key("enter"))
		require.NotNil(t, start)

		handover := fr.Update(start())
		require.NotNil(t, handover)

		msg, ok := handover().(accountdialog.SecretsMsg)
		require.True(t, ok, "the save hands over to the secrets store")
		assert.Equal(t, accountstest.YouTubeKey, msg.Key)
		assert.Contains(t, fr.Frame(), "╭─ Edit YouTube")
		assert.Equal(t, typed, fieldRow(t, fr.Rig, "Client secret"), "the dialog stays until the flow opens it again")

		adder.StartErr = nil

		openFlow(fr.Rig, msg)

		again := fr.Frame()
		assert.Contains(t, again, "╭─ Edit YouTube")
		assert.NotEqual(t, typed, fieldRow(t, fr.Rig, "Client secret"), "the flow opens a dialog anew")
		assert.Equal(t, youtubelogin.ModeBoth, youTubeMode(again))

		gone := msg
		gone.Key = "youtube:99"

		openFlow(fr.Rig, gone)
		assert.Equal(t, again, fr.Frame(), "a source the sources do not list opens nothing")
	})
}

// TestRelinkedServer covers a server signed in to again taking its old connection's place in the
// sources.
//
// It is tested at once and listed again while it is active. A failed sign-in is logged. The new
// connection carries an error, so its listing fails without a server. The commands are not run,
// since the toasts of the servers that need signing in wait on timers.
func TestRelinkedServer(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		fr, _, _ := signInRig(t)
		fr.Put(&source.Connection{
			Browser: rig.ListingBrowser(accountstest.PlexKey, 0, 0), Key: accountstest.PlexKey, Name: "Plex",
			Kind: accounts.KindPlex, Label: "Plex", Status: source.StatusSignIn,
		})
		fr.Send(panelview.ActivateSourceMsg{Key: accountstest.PlexKey, Step: 0})
		require.Contains(t, sidebarSources(fr.Rig), "▎ ● Plex 0", "Plex is active")

		conn := accountstest.Served(t, &accounts.Account{ID: 4, Name: "Plex", Kind: accounts.KindPlex}, nil, errFake)

		cmd := fr.Update(ask.ServerAddedMsg{Err: nil, Conn: conn, Owner: nil, Albums: ask.NoCount, Gen: 0, Relinked: true})
		assert.NotNil(t, cmd, "the active source is listed again")

		assert.Contains(t, sidebarSources(fr.Rig), "▎ × Plex offline",
			"the new connection replaces the old one, which stays active")
		assert.Contains(t, fr.Frame(), "─ Plex ─ Plex ", "the card shows")
		assert.Contains(t, cardTitle(t, fr.Rig, "Plex"), style.GlyphLoading+" checking", "the card tests the server at once")

		fr.Update(ask.ServerAddedMsg{Err: errFake, Conn: conn, Owner: nil, Albums: ask.NoCount, Gen: 0, Relinked: true})
		assert.Contains(t, fr.log.String(), "could not sign in to the server")
	})
}

// cardTitle returns the top row of the Sources view's card of the source with name.
//
// Parameters:
//   - t: the test.
//   - r: the rig.
//   - name: the source's name.
//
// Returns:
//   - string: the row.
func cardTitle(t *testing.T, r *rig.Rig, name string) string {
	t.Helper()

	_, row := r.Cell("╭─ " + name + " ─")

	return r.Lines()[row]
}

// editRig returns the flow rig with the Jellyfin and Plex servers and YouTube, and their sources
// after Zed.
//
// Parameters:
//   - t: the test.
//   - options: the changes to the options.
//
// Returns:
//   - *flowRig: the rig.
func editRig(t *testing.T, options ...flowOption) *flowRig {
	t.Helper()

	return newFlowRig(t, nil, false, []source.Connection{
		{Key: accountstest.JellyfinKey, Name: "Jellyfin", Kind: accounts.KindJellyfin, Label: "Jellyfin", Status: source.StatusConnected},
		{Key: accountstest.PlexKey, Name: "Plex", Kind: accounts.KindPlex, Label: "Plex", Status: source.StatusConnected},
		youtubeSource(source.StatusConnected),
	}, append([]flowOption{withYouTube(newFakeYouTube(t))}, options...)...)
}

// editAsk returns the ask of a source's Edit button, for a source whose card names no address,
// user or method.
//
// Parameters:
//   - kind: the source's kind.
//   - key: the source's key.
//   - name: the source's name.
//
// Returns:
//   - tea.Msg: the ask.
func editAsk(kind, key, name string) tea.Msg {
	return ask.EditSourceMsg{Kind: kind, Source: ask.Source{Key: key, Name: name, URL: "", User: "", Method: ""}}
}

// TestOpenEdit covers what Edit opens for each source, through the message the cards send.
//
// The local files open the Settings view's Library section, and every other kind opens its Edit
// dialog. A server without an editor opens nothing.
func TestOpenEdit(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		fr := editRig(t)

		fr.Send(panelview.LibrarySettingsMsg{})
		require.Contains(t, fr.Lines()[0], "Settings › Library")

		fr.Press("esc")
		assert.Contains(t, fr.Lines()[0], "Settings › Library",
			"the section's controls have focus, so esc goes back to the section list")

		fr.Press(panelview.TabAlbums.Key())
		require.NotContains(t, fr.Lines()[0], "Settings")

		tests := []struct {
			kind, key, name string
		}{
			{kind: accounts.KindSubsonic, key: "zed:9", name: "Zed"},
			{kind: accounts.KindJellyfin, key: accountstest.JellyfinKey, name: "Jellyfin"},
			{kind: accounts.KindPlex, key: accountstest.PlexKey, name: "Plex"},
			{kind: accounts.KindYouTube, key: accountstest.YouTubeKey, name: "YouTube"},
		}

		for _, tt := range tests {
			fr.Send(editAsk(tt.kind, tt.key, tt.name))
			assert.Contains(t, fr.Frame(), "╭─ Edit "+tt.name, tt.key)
			fr.Press("esc")
		}

		without := editRig(t, withoutSignIn)
		before := without.Frame()

		without.Send(editAsk(accounts.KindSubsonic, "zed:9", "Zed"))
		assert.Equal(t, before, without.Frame(), "no editor, no edit")
		assert.Nil(t, openFlow(without.Rig, editAsk(accounts.KindYouTube, accountstest.YouTubeKey, "YouTube")),
			"YouTube edits through the same accounts")
	})
}

// TestLandEdit covers a saved edit taking the old source's place among the sources by its new name.
//
// The sidebar then names it, and the Sources view's cursor stays on its card. A failed edit is
// logged and changes nothing.
func TestLandEdit(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		fr := editRig(t)
		fr.Press(panelview.TabSources.Key(), "j")
		require.Equal(t, "Jellyfin", cursorCard(t, fr.Rig))

		before := fr.Frame()

		fr.Send(ask.SourceEditedMsg{Err: errors.New("refused"), Owner: nil, Conn: source.Connection{}, Gen: 0})
		assert.Contains(t, fr.log.String(), "could not edit the source")
		assert.Equal(t, before, fr.Frame())

		conn := accountstest.ServerConn(accounts.KindYouTube+":5", "Aardvark", accounts.KindYouTube)

		fr.Press("j", "j")
		require.Equal(t, "YouTube", cursorCard(t, fr.Rig))
		fr.Send(ask.SourceEditedMsg{Err: nil, Owner: nil, Conn: conn, Gen: 0})

		assert.Contains(t, sidebarSources(fr.Rig), "● Aardvark")
		assert.NotContains(t, fr.Frame(), "╭─ YouTube ─")
		assert.Equal(t, "Aardvark", cursorCard(t, fr.Rig), "the cursor follows the renamed card")
	})
}

// TestOpenYouTubeEdit covers the TUI opening the Edit YouTube dialog of a source with how its card
// says it signs in, and opening nothing without a YouTube adder.
func TestOpenYouTubeEdit(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		without := newFlowRig(t, nil, false, []source.Connection{youtubeSource(source.StatusUnchecked)})
		before := without.Frame()

		assert.Nil(t, openFlow(without.Rig, editAsk(accounts.KindYouTube, accountstest.YouTubeKey, "YouTube")))
		assert.Equal(t, before, without.Frame())

		fr := newFlowRig(t, nil, false, []source.Connection{youtubeSource(source.StatusUnchecked)},
			withYouTube(newFakeYouTube(t)))
		openCard(t, fr, "YouTube")

		assert.NotNil(t, openFlow(fr.Rig, fr.Key("e")), "the edit opens at once, without the secrets store")

		shown := fr.Frame()
		assert.Contains(t, shown, "╭─ Edit YouTube")
		assert.Equal(t, youtubelogin.ModeCookies, youTubeMode(shown))
	})
}

// plexChoices returns the Link Plex dialog once the user approved its code for an account with
// the servers named, listed to choose from.
//
// Parameters:
//   - t: the test.
//   - names: the servers' names.
//
// Returns:
//   - *accountdialog.Dialog: the dialog.
func plexChoices(t *testing.T, names ...string) *accountdialog.Dialog {
	t.Helper()

	accts := accountstest.NewAccounts(t)
	accts.Plex.Choices = make([]tv.Resource, 0, len(names))

	for _, name := range names {
		accts.Plex.Choices = append(accts.Plex.Choices, tv.Resource{Name: name})
	}

	d := accountdialog.New(accountdialog.Deps{
		Parent: t.Context(), Accounts: accts, Run: designtest.Run(t), Now: library.BoardNow,
	}, kind.Plex())

	wait, _, ok := d.Land(d.Open()())
	require.True(t, ok)

	calls, batched := wait().(tea.BatchMsg)
	require.True(t, batched)

	_, _, ok = d.Land(calls[0]())
	require.True(t, ok)
	require.Contains(t, drawnDialog(t, d), "Choose a server:")

	t.Cleanup(d.Release)

	return d
}

// keyringOnContinue returns the board's dialog with the focus on Continue and the encrypted file
// still chosen, as shift+tab leaves it.
//
// Returns:
//   - *keyringdialog.Dialog[tea.Msg]: the dialog.
func keyringOnContinue() *keyringdialog.Dialog[tea.Msg] {
	d := keyringBoard()
	d.Key(keymap.PrevFocus, "")

	return d
}
