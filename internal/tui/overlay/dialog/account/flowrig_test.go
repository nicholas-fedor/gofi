// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package account_test

import (
	"context"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/assembly"
	accountstest "github.com/nicholas-fedor/gofi/internal/tui/designtest/accounts"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/rig"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/keyring/mocks"
)

// flowRig is the whole TUI with fake sign-ins for each kind of account-backed source.
//
// It shows at the full layout's size. It lists the local files and a server named Zed.
type flowRig struct {
	*rig.Rig

	// accts hands the sign-ins to the fake of each source's kind.
	accts *accountstest.Accounts
	// log holds what the TUI logged.
	log *strings.Builder
}

// countingSearcher is a source's searcher that counts the searches it runs.
//
// A test sees through it which searcher a listed source holds.
type countingSearcher struct {
	*accountstest.TestedServer

	// searches counts the searches.
	searches int
}

// The SoundCloud source the flows sign in to, and the dialogs they open.
const (
	// soundcloudKey is the source's key.
	soundcloudKey = "soundcloud:6"
	// soundcloudName is the source's name, after its kind.
	soundcloudName = "SoundCloud"
	// keyringTitle is the title of the dialog that opens when no keyring answers.
	keyringTitle = "No keyring available"
)

// Search counts the search and answers nothing.
//
// Returns:
//   - catalog.Results: no results.
//   - error: nil.
func (s *countingSearcher) Search(context.Context, string, catalog.Kind, int) (catalog.Results, error) {
	s.searches++

	return catalog.Results{Artists: nil, Albums: nil, Tracks: nil, Playlists: nil}, nil
}

// soundcloudAccounts returns fake accounts whose SoundCloud adder adds the SoundCloud source the
// boards list.
//
// A test whose TUI waits on a timer builds them outside its synctest bubble. Their fake services
// then serve outside it, and the bubble's clock moves while their listeners wait.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *accountstest.Accounts: the accounts.
func soundcloudAccounts(t *testing.T) *accountstest.Accounts {
	t.Helper()

	accts := accountstest.NewAccounts(t)
	accts.SoundCloud = accountstest.NewSoundCloud(t, new(soundcloudSource()))

	return accts
}

// newFlowRig returns the whole TUI at 120x36 with the sign-ins of the fake accounts.
//
// The TUI lists the local files and a server named Zed. Both answer every search with nothing.
// The TUI logs into the rig's log. A source admin that answers nothing lists its sources. It is
// called inside a synctest bubble.
//
// Parameters:
//   - t: the test.
//   - accts: the fake accounts.
//   - change: changes the options further, or is nil.
//
// Returns:
//   - *flowRig: the rig.
func newFlowRig(t *testing.T, accts *accountstest.Accounts, change func(opts *assembly.Options)) *flowRig {
	t.Helper()

	admin := accountstest.NewSourceAdmin()
	flow := &flowRig{Rig: nil, accts: accts, log: &strings.Builder{}}

	flow.Rig = rig.New(t, &rig.Config{
		Settings: nil,
		Sources: []source.Connection{
			{
				Browser: rig.ListingBrowser(source.LocalKey, 0, 0), Searcher: &accountstest.TestedServer{},
				Key: source.LocalKey, Name: "Local", Kind: source.LocalKey, Status: source.StatusConnected, InSearch: true,
			},
			{
				Browser: rig.ListingBrowser("zed:9", 0, 0), Searcher: &accountstest.TestedServer{}, Key: "zed:9",
				Name: "Zed", Kind: accounts.KindSubsonic, Label: "Subsonic", Status: source.StatusConnected,
				InSearch: true,
			},
		},
		Options: func(opts *assembly.Options) {
			opts.Log = zerolog.New(flow.log)
			opts.Accounts, opts.Backend, opts.SignIn = admin, admin, accts

			if change != nil {
				change(opts)
			}
		},
	})
	flow.Size(120, 36)

	return flow
}

// gateRig returns the flow rig over the fake accounts with a keeper of the secrets store.
//
// The keeper's checks return the answers passed in, one answer per check and in order. Every later
// check returns the last answer. The keeper fails the test unless each answer is asked for.
//
// Parameters:
//   - t: the test.
//   - accts: the fake accounts.
//   - errs: the answers, at least one.
//
// Returns:
//   - *flowRig: the rig.
func gateRig(t *testing.T, accts *accountstest.Accounts, errs ...error) *flowRig {
	t.Helper()

	require.NotEmpty(t, errs)

	keeper := mocks.NewMockKeeper(t)
	for _, err := range errs[:len(errs)-1] {
		keeper.EXPECT().CheckSecrets(mock.Anything).Return(err).Once()
	}

	keeper.EXPECT().CheckSecrets(mock.Anything).Return(errs[len(errs)-1])

	return newFlowRig(t, accts, func(opts *assembly.Options) { opts.Secrets = keeper })
}

// soundcloudSource returns the SoundCloud source the boards list.
//
// The source is connected and in search. It is named after its kind.
//
// Returns:
//   - source.Connection: the source.
func soundcloudSource() source.Connection {
	tested := &accountstest.TestedServer{Err: nil, Tests: 0}

	return source.Connection{
		Browser: nil, Searcher: tested, Test: tested.Test, Err: nil, Key: soundcloudKey, Name: soundcloudName,
		Kind: accounts.KindSoundCloud, Label: soundcloudName, Host: "soundcloud.com", Status: source.StatusConnected,
		InSearch: true, PlaylistsOnly: true,
	}
}

// openFlow gives the TUI the message and delivers the asks its commands make until the frame shows
// the title.
//
// The asks include the secrets gate's. The dialog's own calls are not run.
//
// Parameters:
//   - t: the test.
//   - r: the rig.
//   - msg: the message that starts the flow.
//   - title: the title of the dialog the flow opens.
//
// Returns:
//   - tea.Cmd: the commands left once the dialog shows, such as the dialog's first call.
func openFlow(t *testing.T, r *rig.Rig, msg tea.Msg, title string) tea.Cmd {
	t.Helper()

	pending := []tea.Cmd{r.Update(msg)}

	for len(pending) > 0 && !strings.Contains(r.Frame(), title) {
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

	require.Contains(t, r.Frame(), title, "the flow opens its dialog")

	return tea.Batch(pending...)
}
