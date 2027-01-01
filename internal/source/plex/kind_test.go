// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package plex

import (
	"context"
	"maps"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/plextest"
	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/accounts/manager"
	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/secrets/secretstest"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/plex/pms"
	"github.com/nicholas-fedor/gofi/internal/source/plex/tv"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// testPoll is how long the tests' waits for approval sleep between checks.
const testPoll = time.Millisecond

// openManager returns an accounts manager of Plex servers over a fresh database. Its secrets store
// opens through open, and it signs in at plexTV. It also returns the database and the playback
// sources the manager registers.
//
// Parameters:
//   - t: the test.
//   - open: opens the secrets store, or nil for none.
//   - plexTV: plex.tv's address.
//
// Returns:
//   - *manager.Manager: the manager.
//   - *store.Store: the database.
//   - *source.Registry: the registry the servers join.
func openManager(
	t *testing.T, open func(ctx context.Context) (secrets.Store, error), plexTV string,
) (*manager.Manager, *store.Store, *source.Registry) {
	t.Helper()

	db := openStore(t)
	enlisted := source.NewRegistry()
	accts := manager.New(&manager.Options{
		Registry: enlisted, Removed: nil, Creds: secrets.NewHolder(nil, open, nil), HTTP: httpx.NewClient(),
		DB: db, Settings: settings.New(db, settings.Builtin()),
		Kinds: map[string]accounts.Kind{accounts.KindPlex: Kind{TV: plexTV, Poll: testPoll}},
	})

	return accts, db, enlisted
}

// noInputs returns the inputs of a sign-in without a server's name.
//
// Returns:
//   - *signin.Inputs: the inputs.
func noInputs() *signin.Inputs {
	return &signin.Inputs{Text: nil, Secrets: nil}
}

// chosen takes a flow's first two steps, which show the code and offer the servers, and picks the
// first server.
//
// Parameters:
//   - t: the test.
//   - flow: the flow.
//   - err: the failure of the flow's start.
//
// Returns:
//   - signin.Choose: the servers offered.
func chosen(t *testing.T, flow signin.Flow, err error) signin.Choose {
	t.Helper()

	require.NoError(t, err)

	step, err := flow.Next(t.Context())
	require.NoError(t, err)

	prompt, ok := step.(signin.Prompt)
	require.True(t, ok)
	assert.Equal(t, plextest.LinkCode, prompt.Code)
	assert.Equal(t, tv.LinkPage, prompt.URL)

	step, err = flow.Next(t.Context())
	require.NoError(t, err)

	choose, ok := step.(signin.Choose)
	require.True(t, ok)
	require.NoError(t, choose.Pick(0))

	return choose
}

// TestKindFlow covers a sign-in with the short code:
//   - The code and the page to enter it on.
//   - The account's server offered after the approval.
//   - A choice outside the offer, and the refusal of a frontend that does not ask.
//   - The result with both tokens and the server's summary.
//   - No step after it.
func TestKindFlow(t *testing.T) {
	t.Parallel()

	fake := plextest.New(t, 1, [2]int{1, 0})
	kind := Kind{TV: fake.URL(), Poll: testPoll}

	flow, err := kind.Begin(t.Context(), signin.MethodCode, noInputs(), nil, nil, httpx.NewClient())
	choose := chosen(t, flow, err)
	assert.Equal(t, []string{plextest.ServerName}, choose.Options)
	require.ErrorIs(t, choose.Pick(1), signin.ErrNoChoice)
	require.ErrorIs(t, choose.Several, signin.ErrSeveralChoices)
	require.EqualError(t, choose.Several, "the Plex account has several servers", "the refusal of a frontend that does not ask")

	step, err := flow.Next(t.Context())
	require.NoError(t, err)

	done, ok := step.(signin.Done)
	require.True(t, ok)
	assert.Equal(t, "Plex server "+plextest.ServerName, done.Result.Summary)
	assert.Equal(t, fake.ServerToken(), done.Result.Secrets[tv.FieldToken].Reveal())
	assert.Equal(t, plextest.Machine, done.Result.Extra[tv.ExtraMachine])

	_, err = flow.Next(t.Context())
	require.ErrorIs(t, err, signin.ErrFlowDone)
	require.NoError(t, flow.Close())

	_, err = kind.Begin(t.Context(), "pin", noInputs(), nil, nil, nil)
	require.ErrorIs(t, err, signin.ErrUnknownMethod)
}

// TestKindLink covers a sign-in whose prompt has a link to open. It also covers the server a
// sign-in names, which must be on the account.
func TestKindLink(t *testing.T) {
	t.Parallel()

	fake := plextest.New(t, 0, [2]int{1, 0})
	kind := Kind{TV: fake.URL(), Poll: testPoll}
	named := &signin.Inputs{Text: map[string]string{signin.FieldServer: "attic"}, Secrets: nil}

	flow, err := kind.Begin(t.Context(), signin.MethodLink, named, nil, nil, httpx.NewClient())
	require.NoError(t, err)

	step, err := flow.Next(t.Context())
	require.NoError(t, err)

	prompt, ok := step.(signin.Prompt)
	require.True(t, ok)
	assert.Contains(t, prompt.URL, "code=abcdefgh")

	_, err = flow.Next(t.Context())
	require.ErrorIs(t, err, tv.ErrNoServer, "the account has no server named attic")
}

// TestKindThroughManager covers the accounts manager signing in to Plex:
//   - An add of the one server offered.
//   - A sign-in again offers the server the source was added with and keeps its ID.
//   - A sign-in again for a server gone from the account.
//   - A sign-in that fails before it reaches plex.tv when no secrets store can be opened.
func TestKindThroughManager(t *testing.T) {
	t.Parallel()

	fake := plextest.New(t, 0, [2]int{1, 0})
	creds, ctx := secretstest.NewMemory(), t.Context()
	accts, db, enlisted := openManager(t, func(context.Context) (secrets.Store, error) { return creds, nil }, fake.URL())

	flow, err := accts.Begin(ctx, accounts.KindPlex, signin.MethodCode, noInputs())
	chosen(t, flow, err)

	added, _, err := accts.Add(ctx, accounts.KindPlex, "", flow)
	require.NoError(t, err)
	assert.Equal(t, tv.Name, added.Name)
	_, err = enlisted.Lookup(added.Key)
	require.NoError(t, err)
	assert.Len(t, creds.Items(), 2)

	fake.Expire()

	flow, err = accts.BeginAgain(ctx, added.Key, signin.MethodCode, noInputs())
	chosen(t, flow, err)

	relinked, err := accts.SignInAgain(ctx, added.Key, flow)
	require.NoError(t, err)
	assert.Equal(t, added.Key, relinked.Key, "the account keeps its ID")

	stored, err := accts.ByKey(ctx, added.Key)
	require.NoError(t, err)

	token, err := creds.Get(ctx, secrets.Item(stored.ID, tv.FieldToken))
	require.NoError(t, err)
	assert.Equal(t, fake.ServerToken(), token.Reveal(), "the server's new token is kept")

	moved := signin.Result{
		Secrets: map[string]secrets.Secret{"token": secrets.New("t")},
		Extra:   map[string]string{tv.ExtraMachine: "elsewhere", tv.ExtraClient: "c"},
		Name:    "", URL: stored.URL, User: stored.User, Software: "", Summary: "", Albums: 0,
	}
	_, err = accounts.RecordAgain(ctx, db, creds, Kind{}, &stored, &moved)
	require.NoError(t, err)

	flow, err = accts.BeginAgain(ctx, added.Key, signin.MethodCode, noInputs())
	require.NoError(t, err)

	_, err = flow.Next(ctx)
	require.NoError(t, err)

	_, err = flow.Next(ctx)
	require.ErrorContains(t, err, "the Plex server is not on this account")

	closed, _, _ := openManager(t, nil, fake.URL())

	_, err = closed.Begin(ctx, accounts.KindPlex, signin.MethodCode, noInputs())
	require.ErrorIs(t, err, secrets.ErrNotOpen)
}

// TestKindCheck covers checking a Plex source with its stored tokens.
func TestKindCheck(t *testing.T) {
	t.Parallel()

	fake := plextest.New(t, 0, [2]int{1, 0})
	creds, ctx := secretstest.NewMemory(), t.Context()
	accts, _, _ := openManager(t, func(context.Context) (secrets.Store, error) { return creds, nil }, fake.URL())

	flow, err := accts.Begin(ctx, accounts.KindPlex, signin.MethodCode, noInputs())
	chosen(t, flow, err)

	added, _, err := accts.Add(ctx, accounts.KindPlex, "", flow)
	require.NoError(t, err)

	acct, err := accts.ByKey(ctx, added.Key)
	require.NoError(t, err)

	found, err := accounts.Check(ctx, creds, Kind{TV: fake.URL(), Poll: testPoll}, &acct, httpx.NewClient())
	require.NoError(t, err)
	assert.Equal(t, acct.Extra, found.Extra)
}

// TestKindConnect covers a server built from complete details, which offers the playlist orders a
// Plex server lists in. It also covers the refusals for missing details and bad addresses.
func TestKindConnect(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	acct := accounts.Account{
		Kind: accounts.KindPlex, Name: "den", URL: "https://den.example:32400",
		Extra: map[string]string{tv.ExtraClient: "c", tv.ExtraMachine: "m"},
	}
	fields := map[string]secrets.Secret{tv.FieldToken: secrets.New("t"), tv.FieldAccount: secrets.New("a")}
	client := httpx.NewClient()

	conn := Kind{}.Connect(ctx, &acct, storedFor(t, &acct, fields), client)
	require.NoError(t, conn.Err)
	assert.Equal(t, playlistSorts(), conn.PlaylistSorts)

	conn = Kind{}.Connect(ctx, &acct, storedFor(t, &acct, map[string]secrets.Secret{}), client)
	require.ErrorIs(t, conn.Err, accounts.ErrMissingDetails)

	conn = Kind{}.Connect(ctx, &acct, storedFor(t, &acct, map[string]secrets.Secret{tv.FieldToken: secrets.New("t")}), client)
	require.ErrorIs(t, conn.Err, accounts.ErrMissingDetails, "no account token")

	bad := acct
	bad.URL = "den.example"
	conn = Kind{}.Connect(ctx, &bad, storedFor(t, &bad, fields), client)
	require.ErrorIs(t, conn.Err, pms.ErrBadResponse)

	badTV := acct
	badTV.Extra = map[string]string{tv.ExtraClient: "c", tv.ExtraMachine: "m", tv.ExtraTV: "::"}
	conn = Kind{}.Connect(ctx, &badTV, storedFor(t, &badTV, fields), client)
	require.ErrorIs(t, conn.Err, pms.ErrBadResponse)
}

// storedFor returns a secrets store that holds fields for acct, and sets the Fields of acct to
// their names.
//
// Parameters:
//   - t: the test.
//   - acct: the account.
//   - fields: the credential fields.
//
// Returns:
//   - secrets.Store: the store.
func storedFor(t *testing.T, acct *accounts.Account, fields map[string]secrets.Secret) secrets.Store {
	t.Helper()

	creds := secretstest.NewMemory()
	acct.Fields = slices.Sorted(maps.Keys(fields))

	for name, value := range fields {
		require.NoError(t, creds.Set(t.Context(), map[string]secrets.Secret{secrets.Item(acct.ID, name): value}))
	}

	return creds
}

// TestKindRevise covers an edit, which changes the account's name alone, while Revise leaves the
// account as it is.
func TestKindRevise(t *testing.T) {
	t.Parallel()

	acct := accounts.Account{ID: 3, Name: "den", URL: "https://example.com", Extra: map[string]string{"a": "b"}}
	moved := &signin.Inputs{Text: map[string]string{signin.FieldURL: "https://elsewhere.example"}, Secrets: nil}

	revised, err := Kind{TV: "", Poll: testPoll}.Revise(&acct, moved)
	require.NoError(t, err)
	assert.Equal(t, acct, revised)
}

// TestMethods covers the sign-in methods the kind declares, each started by Begin with the fields
// it declares, and the refusal of a method the kind does not declare.
func TestMethods(t *testing.T) {
	t.Parallel()

	values := map[string]string{signin.FieldServer: "Den"}
	given := map[string]secrets.Secret{}
	kind := Kind{TV: "", Poll: time.Millisecond}
	methods := kind.Methods()

	assert.Equal(t, []string{signin.MethodCode, signin.MethodLink}, methodNames(methods))

	for i := range methods {
		flow, err := kind.Begin(
			t.Context(), methods[i].Name, methods[i].Inputs(values, given), nil, nil, nil,
		)
		require.NoError(t, err, methods[i].Name)
		require.NoError(t, flow.Close())
	}

	_, err := kind.Begin(t.Context(), "nothing", &signin.Inputs{Text: nil, Secrets: nil}, nil, nil, nil)
	require.ErrorIs(t, err, signin.ErrUnknownMethod)
}

// methodNames returns the names of methods, in order.
//
// Parameters:
//   - methods: the methods.
//
// Returns:
//   - []string: the names.
func methodNames(methods []signin.Method) []string {
	names := make([]string, 0, len(methods))
	for i := range methods {
		names = append(names, methods[i].Name)
	}

	return names
}

// TestKindDeclaration covers what a Plex server tells the frontends:
//   - a sign-in by linking, and the page its code is entered at.
//   - tracks that are neither videos nor posted by users.
//   - an edit that renames and can link again.
//   - the credential items a sign-in keeps, whose names must never change because gofi reads the
//     stored tokens by them.
func TestKindDeclaration(t *testing.T) {
	t.Parallel()

	decl := Kind{}.Declaration()

	assert.Equal(t, accounts.KindPlex, decl.Name)
	assert.Equal(t, "Plex", decl.Label)
	assert.True(t, decl.Links())
	assert.False(t, decl.PlaysVideos)
	assert.False(t, decl.UserPosted)
	assert.True(t, decl.Renames)
	assert.True(t, decl.Relink)
	assert.True(t, decl.EditOpensStore(), "linking again keeps credentials")
	assert.Empty(t, decl.EditFields, "an edit renames alone")

	code, err := signin.MethodNamed(decl.Methods, signin.MethodCode)
	require.NoError(t, err)
	assert.Equal(t, "https://plex.tv/link", code.Page)
	assert.Equal(t, "token", tv.FieldToken)
	assert.Equal(t, "account", tv.FieldAccount)
}

// TestKindEdits covers a Plex edit, which renames alone or links again with a code.
func TestKindEdits(t *testing.T) {
	t.Parallel()

	kind := Kind{}
	acct := accounts.Account{Kind: accounts.KindPlex, URL: "https://10.0.0.2:32400", User: "nick"}
	none := signin.Inputs{Text: nil, Secrets: nil}

	assert.Empty(t, kind.MethodOf(&acct))
	require.NoError(t, kind.CheckEdit(&acct, &none))

	summary, err := kind.Summary(&acct)
	require.NoError(t, err)
	assert.Equal(t, "nick at https://10.0.0.2:32400", summary)

	plan, err := kind.PlanEdit(&acct, &none)
	require.NoError(t, err)
	assert.Equal(t, accounts.EditPlan{SignIn: "", Method: "", Forget: nil}, plan)

	plan, err = kind.PlanEdit(&acct, &signin.Inputs{Text: nil, Secrets: nil, SignInAgain: true})
	require.NoError(t, err)
	assert.Equal(t, signin.MethodCode, plan.SignIn)
}

// TestKindSameLibrary covers which links give a Plex source another library, which is one to another
// server.
func TestKindSameLibrary(t *testing.T) {
	t.Parallel()

	tests := []struct {
		// name names the case.
		name string
		// before holds the account's details before the edit.
		before map[string]string
		// after holds them after it.
		after map[string]string
		// want is whether the library is the same.
		want bool
	}{
		{
			name: "the same user", want: true,
			before: map[string]string{tv.ExtraMachine: "m1", tv.ExtraUser: "u1"},
			after:  map[string]string{tv.ExtraMachine: "m1", tv.ExtraUser: "u1"},
		},
		{
			name: "another user", want: false,
			before: map[string]string{tv.ExtraMachine: "m1", tv.ExtraUser: "u1"},
			after:  map[string]string{tv.ExtraMachine: "m1", tv.ExtraUser: "u2"},
		},
		{
			name: "a user not known before", want: true,
			before: map[string]string{tv.ExtraMachine: "m1"},
			after:  map[string]string{tv.ExtraMachine: "m1", tv.ExtraUser: "u2"},
		},
		{
			name: "another server", want: false,
			before: map[string]string{tv.ExtraMachine: "m1", tv.ExtraUser: "u1"},
			after:  map[string]string{tv.ExtraMachine: "m2", tv.ExtraUser: "u1"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			before, after := accounts.Account{Extra: tt.before}, accounts.Account{Extra: tt.after}
			assert.Equal(t, tt.want, Kind{}.SameLibrary(&before, &after))
		})
	}
}
