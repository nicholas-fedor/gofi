// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package manager

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/secrets/secretstest"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// fakeKind signs in to a source of its own in one step and finds what the test says. It records
// the inputs of each sign-in and the accounts it checks.
type fakeKind struct {
	// err fails each sign-in and check when set.
	err error
	// found is what each sign-in and check finds.
	found signin.Result
	// users are the users each sign-in was given, in order.
	users []string
	// checked are the accounts each check signed in as, in order.
	checked []accounts.Account
	// connect builds the servers, or is nil for none.
	connect connectKind
	// ready is what Ready returns.
	ready error
	// decl is what Declaration returns beyond the kind's name.
	decl accounts.Declaration
	// plan is what PlanEdit returns.
	plan accounts.EditPlan
	// renew is the token each check stores in place of the one it spent, or empty for none.
	renew secrets.Secret
	// refuse is what CheckEdit returns.
	refuse error
	// readied counts the calls to Ready.
	readied int
}

// The fake is a kind the manager signs in to.
var _ accounts.Kind = (*fakeKind)(nil)

// Begin starts a sign-in of one step, refusing a method other than password.
//
// Parameters:
//   - method: the method.
//   - in: the inputs.
//
// Returns:
//   - signin.Flow: the flow.
//   - error: [signin.ErrUnknownMethod].
func (k *fakeKind) Begin(
	_ context.Context, method string, in *signin.Inputs, _ *accounts.Account, _ secrets.Store, _ *http.Client,
) (signin.Flow, error) {
	if method != signin.FieldPassword {
		return nil, signin.ErrUnknownMethod
	}

	k.users = append(k.users, in.Text[signin.FieldUser])

	return signin.Once(func(context.Context) (signin.Result, error) { return k.found, k.err }), nil
}

// Check records the account, stores the renewed token the test gives, and finds what the test
// says.
//
// Parameters:
//   - ctx: bounds the write.
//   - acct: the account.
//   - creds: the store the renewed token goes to.
//
// Returns:
//   - signin.Result: found.
//   - error: err, or the store's refusal.
func (k *fakeKind) Check(
	ctx context.Context, acct *accounts.Account, _ map[string]secrets.Secret, creds secrets.Store, _ *http.Client,
) (signin.Result, error) {
	k.checked = append(k.checked, *acct)

	if !k.renew.Empty() {
		err := creds.Set(ctx, map[string]secrets.Secret{secrets.Item(acct.ID, "token"): k.renew})
		if err != nil {
			return signin.Result{}, err
		}
	}

	return k.found, k.err
}

// Keeps reports that every sign-in keeps credentials.
//
// Returns:
//   - bool: true.
func (*fakeKind) Keeps(string) bool {
	return true
}

// Methods returns no sign-in method, since the tests begin with any.
//
// Returns:
//   - []signin.Method: none.
func (*fakeKind) Methods() []signin.Method {
	return nil
}

// Revise returns the account at the address and as the user the edit gives.
//
// Parameters:
//   - acct: the account.
//   - in: what the edit gives.
//
// Returns:
//   - Account: the account after the edit.
//   - error: as [accounts.Readdress] returns.
func (*fakeKind) Revise(acct *accounts.Account, in *signin.Inputs) (accounts.Account, error) {
	return accounts.Readdress(acct, in)
}

// Connect builds the server with connect.
//
// Parameters:
//   - ctx: bounds the credential reads.
//   - acct: the account.
//   - creds: the secrets store.
//   - client: the HTTP client.
//
// Returns:
//   - source.Connection: the source, failing with the refusal without connect.
func (k *fakeKind) Connect(
	ctx context.Context, acct *accounts.Account, creds secrets.Store, client *http.Client,
) source.Connection {
	if k.connect == nil {
		return accounts.Served(acct, nil, errRefused)
	}

	return k.connect.Connect(ctx, acct, creds, client)
}

// signInFixture returns a manager over a fresh database whose kind subsonic is kind. It also
// returns the secrets store and the registry of the players the manager registers.
//
// Parameters:
//   - t: the test.
//   - kind: the kind.
//
// Returns:
//   - *Manager: the manager.
//   - *secretstest.Memory: the secrets store.
//   - *source.Registry: the registry the sources join.
func signInFixture(t *testing.T, kind *fakeKind) (*Manager, *secretstest.Memory, *source.Registry) {
	t.Helper()

	db, creds, registered := openStore(t), secretstest.NewMemory(), source.NewRegistry()
	var got []string

	kind.connect = stubOpener(t, &got)
	manager := New(&Options{
		Registry: registered, Removed: nil, Creds: secrets.NewHolder(creds, nil, nil), HTTP: http.DefaultClient,
		DB: db, Settings: settings.New(db, settings.Builtin()),
		Kinds: map[string]accounts.Kind{accounts.KindSubsonic: kind},
	})

	return manager, creds, registered
}

// passwordIn returns the inputs of a password sign-in as user.
//
// Parameters:
//   - user: the user.
//
// Returns:
//   - *signin.Inputs: the inputs.
func passwordIn(user string) *signin.Inputs {
	return &signin.Inputs{Text: map[string]string{signin.FieldUser: user}, Secrets: nil}
}

// addThrough adds the source a password sign-in as in finds through manager, as the add
// dialog does.
//
// Parameters:
//   - t: the test.
//   - manager: the manager.
//   - method: the sign-in method.
//   - in: the inputs.
//
// Returns:
//   - source.Connection: the source's connection.
//   - signin.Result: what the sign-in found.
//   - error: the start's or the add's failure.
func addThrough(t *testing.T, manager *Manager, method string, in *signin.Inputs) (source.Connection, signin.Result, error) {
	t.Helper()

	flow, err := manager.Begin(t.Context(), accounts.KindSubsonic, method, in)
	if err != nil {
		return source.Connection{}, signin.Result{}, err
	}

	return manager.Add(t.Context(), accounts.KindSubsonic, "", flow)
}

// signInAgainThrough signs in to the source with key again through manager, as the sign-in
// dialog does.
//
// Parameters:
//   - t: the test.
//   - manager: the manager.
//   - key: the source's key.
//   - in: the inputs.
//
// Returns:
//   - source.Connection: the source's new connection.
//   - error: the start's or the sign-in's failure.
func signInAgainThrough(t *testing.T, manager *Manager, key string, in *signin.Inputs) (source.Connection, error) {
	t.Helper()

	flow, err := manager.BeginAgain(t.Context(), key, signin.FieldPassword, in)
	if err != nil {
		return source.Connection{}, err
	}

	return manager.SignInAgain(t.Context(), key, flow)
}

// TestManagerSignIn covers the manager's sign-ins through a kind:
//   - a test, which stores nothing.
//   - an add, which stores the account the sign-in found under a free name with its credentials
//     and registers it.
//   - a second add of the same name.
//   - signing in again, which keeps the account's ID and stores the new address and credentials.
//   - a kind the manager does not know.
//   - a method the kind does not offer.
func TestManagerSignIn(t *testing.T) {
	t.Parallel()

	kind := &fakeKind{err: nil, users: nil, checked: nil, found: signin.Result{
		Secrets: map[string]secrets.Secret{"token": secrets.New("t1")}, Extra: map[string]string{"userId": "u"},
		Name: "Navidrome", URL: "https://music.home.lan", User: "nick", Software: "navidrome", Summary: "Navidrome 0.58",
		Albums: 12,
	}}
	manager, creds, registered := signInFixture(t, kind)
	ctx := t.Context()

	tested, err := manager.Test(ctx, accounts.KindSubsonic, signin.FieldPassword, passwordIn("nick"))
	require.NoError(t, err)
	assert.Equal(t, 12, tested.Albums)
	assert.Empty(t, creds.Items(), "a test stores nothing")

	first, found, err := addThrough(t, manager, signin.FieldPassword, passwordIn("nick"))
	require.NoError(t, err)
	assert.Equal(t, "Navidrome 0.58", found.Summary)
	assert.Equal(t, "Navidrome", first.Name)
	assert.True(t, plays(registered, first.Key))

	stored, err := manager.ByKey(ctx, first.Key)
	require.NoError(t, err)
	assert.Equal(t, "navidrome", stored.Server)
	assert.Equal(t, map[string]string{"userId": "u"}, stored.Extra)
	assert.Len(t, creds.Items(), 1)

	second, _, err := addThrough(t, manager, signin.FieldPassword, passwordIn("nick"))
	require.NoError(t, err)
	assert.Equal(t, "Navidrome-2", second.Name)

	kind.found.URL, kind.found.Secrets = "https://moved.home.lan", map[string]secrets.Secret{"token": secrets.New("t2")}

	again, err := signInAgainThrough(t, manager, first.Key, passwordIn("nick"))
	require.NoError(t, err)
	assert.Equal(t, first.Key, again.Key, "the account keeps its ID")
	assert.Equal(t, "moved.home.lan", again.Host)
	assert.Equal(t, "Navidrome", again.Name)

	_, err = manager.Test(ctx, "funkwhale", signin.FieldPassword, passwordIn("nick"))
	require.ErrorIs(t, err, ErrUnknownKind)

	_, err = manager.Begin(ctx, accounts.KindSubsonic, "pin", passwordIn("nick"))
	require.ErrorIs(t, err, signin.ErrUnknownMethod)

	kind.err = errRefused

	_, _, err = addThrough(t, manager, signin.FieldPassword, passwordIn("nick"))
	require.ErrorIs(t, err, errRefused)

	all, err := accounts.List(ctx, manager.DB())
	require.NoError(t, err)
	assert.Len(t, all, 2, "a refused add stores nothing")
	assert.Equal(t, []string{"nick", "nick", "nick", "nick", "nick"}, kind.users)
}

// TestManagerAddClosed covers starting an add with no secrets store, which fails before the
// sign-in begins, so nothing reaches the service.
func TestManagerAddClosed(t *testing.T) {
	t.Parallel()

	kind := &fakeKind{err: nil, users: nil, checked: nil, found: signin.Result{}}
	db := openStore(t)
	manager := New(&Options{
		Registry: source.NewRegistry(), Removed: nil, Creds: secrets.NewHolder(nil, nil, nil), HTTP: http.DefaultClient,
		DB: db, Settings: settings.New(db, settings.Builtin()), Kinds: map[string]accounts.Kind{accounts.KindSubsonic: kind},
	})

	_, err := manager.Begin(t.Context(), accounts.KindSubsonic, signin.FieldPassword, passwordIn("nick"))
	require.ErrorIs(t, err, secrets.ErrNotOpen)
	assert.Empty(t, kind.users, "nothing signs in")
}

// TestManagerTestEdit covers testing an edit through a kind:
//   - an edit that gives a password signs in again and needs no secrets store.
//   - an edit that keeps the credentials checks them at the address and as the user the edit
//     leaves.
//   - the refusals of an address that holds credentials, a source no kind serves and a key no
//     source has.
func TestManagerTestEdit(t *testing.T) {
	t.Parallel()

	kind := &fakeKind{err: nil, users: nil, checked: nil, found: signin.Result{Summary: "Navidrome 0.58"}}
	manager, creds, _ := signInFixture(t, kind)
	ctx := t.Context()

	added, err := accounts.Add(ctx, manager.DB(), creds, navidrome(), map[string]secrets.Secret{"token": secrets.New("t")})
	require.NoError(t, err)

	given := passwordIn("other")
	given.Secrets = map[string]secrets.Secret{signin.FieldPassword: secrets.New("pw")}

	found, err := manager.TestEdit(ctx, added.Key(), signin.FieldPassword, given)
	require.NoError(t, err)
	assert.Equal(t, "Navidrome 0.58", found.Summary)
	assert.Equal(t, []string{"other"}, kind.users)
	assert.Empty(t, kind.checked)

	moved := &signin.Inputs{Text: map[string]string{signin.FieldURL: "https://moved.example"}, Secrets: nil}

	_, err = manager.TestEdit(ctx, added.Key(), signin.FieldPassword, moved)
	require.NoError(t, err)
	require.Len(t, kind.checked, 1)
	assert.Equal(t, "https://moved.example", kind.checked[0].URL)
	assert.Equal(t, "nick", kind.checked[0].User, "an edit that leaves the user out keeps it")

	leaky := &signin.Inputs{Text: map[string]string{signin.FieldURL: "https://nick:pw@music.example"}, Secrets: nil}

	_, err = manager.TestEdit(ctx, added.Key(), signin.FieldPassword, leaky)
	require.ErrorIs(t, err, accounts.ErrURLSecrets)

	_, err = manager.TestEdit(ctx, "subsonic:99", signin.FieldPassword, moved)
	require.ErrorIs(t, err, accounts.ErrNoAccount)

	other := navidrome()
	other.Kind, other.Name = accounts.KindPlex, "plex"

	plex, err := accounts.Add(ctx, manager.DB(), creds, other, nil)
	require.NoError(t, err)

	_, err = manager.TestEdit(ctx, plex.Key(), signin.FieldPassword, moved)
	require.ErrorIs(t, err, ErrUnknownKind)
	assert.Len(t, kind.checked, 1, "only the first edit that keeps the credentials was checked")
}

// Declaration declares what the test gives, named fake when the test names it nothing.
//
// Returns:
//   - accounts.Declaration: the declaration.
func (k *fakeKind) Declaration() accounts.Declaration {
	decl := k.decl
	if decl.Name == "" {
		decl.Name = "fake"
	}

	return decl
}

// Ready counts the call and fails as the test says.
//
// Returns:
//   - error: the test's failure, or nil.
func (k *fakeKind) Ready(context.Context) error {
	k.readied++

	return k.ready
}

// MethodOf tells no methods apart.
//
// Returns:
//   - string: "".
func (*fakeKind) MethodOf(*accounts.Account) string {
	return ""
}

// Summary describes the account as a server's.
//
// Parameters:
//   - acct: the account.
//
// Returns:
//   - string: the summary.
//   - error: nil.
func (*fakeKind) Summary(acct *accounts.Account) (string, error) {
	return acct.Summary(), nil
}

// CheckEdit refuses as the test says.
//
// Returns:
//   - error: the test's refusal, or nil.
func (k *fakeKind) CheckEdit(*accounts.Account, *signin.Inputs) error {
	return k.refuse
}

// PlanEdit plans what the test says, and a sign-in again with a password for an edit that asks to
// sign in again.
//
// Parameters:
//   - in: what the edit gives, and whether it asks to sign in again.
//
// Returns:
//   - accounts.EditPlan: the plan.
//   - error: nil.
func (k *fakeKind) PlanEdit(_ *accounts.Account, in *signin.Inputs) (accounts.EditPlan, error) {
	plan := k.plan
	if in.SignInAgain {
		plan.SignIn = signin.MethodPassword
	}

	return plan, nil
}

// TestApproved covers the step after a sign-in's approval: its result comes with a context that
// a cancel of the step's context leaves running, and a refused sign-in comes with neither.
func TestApproved(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	flow := signin.Once(func(context.Context) (signin.Result, error) { return signin.Result{Name: "den"}, nil })

	found, finishing, release, err := approved(ctx, flow)
	require.NoError(t, err)
	t.Cleanup(release)

	cancel()

	assert.Equal(t, "den", found.Name)
	require.NoError(t, finishing.Err(), "a cancel after the approval leaves the store running")

	refused := signin.Once(func(context.Context) (signin.Result, error) { return signin.Result{}, errRefused })

	_, finishing, release, err = approved(t.Context(), refused)
	require.ErrorIs(t, err, errRefused)
	assert.Nil(t, finishing)
	assert.Nil(t, release)
}

// TestManagerBeginReady covers the readiness rule of an add: a kind that is not ready refuses the
// add before the secrets store opens or the sign-in starts. A sign-in to a source again never asks,
// so a user can still repair a source.
func TestManagerBeginReady(t *testing.T) {
	t.Parallel()

	errNoTool := errors.New("the tool is not installed")
	kind := &fakeKind{err: nil, users: nil, checked: nil, found: signin.Result{
		Name: "Navidrome", URL: "https://music.example", Secrets: map[string]secrets.Secret{"token": secrets.New("t")},
	}, ready: errNoTool}
	manager, creds, _ := signInFixture(t, kind)
	ctx := t.Context()

	_, err := manager.Begin(ctx, accounts.KindSubsonic, signin.MethodPassword, passwordIn("nick"))
	require.ErrorIs(t, err, errNoTool)
	assert.Empty(t, kind.users, "nothing signs in before the kind is ready")
	assert.Equal(t, 1, kind.readied)

	kind.ready = nil
	_, _, err = addThrough(t, manager, signin.MethodPassword, passwordIn("nick"))
	require.NoError(t, err)

	all, err := manager.Accounts(ctx)
	require.NoError(t, err)
	require.Len(t, all, 1)

	kind.ready = errNoTool
	flow, err := manager.BeginAgain(ctx, all[0].Key(), signin.MethodPassword, passwordIn("nick"))
	require.NoError(t, err, "a sign-in again repairs a source the kind is not ready for")
	require.NoError(t, flow.Close())
	assert.Equal(t, 2, kind.readied)
	assert.NotEmpty(t, creds.Items())
}

// TestManagerAddNamed covers the name an add gives a source: the one the user typed, or a free one
// built from what the sign-in found when the user named none.
func TestManagerAddNamed(t *testing.T) {
	t.Parallel()

	kind := &fakeKind{err: nil, users: nil, checked: nil, found: signin.Result{
		Name: "Navidrome", URL: "https://music.example", Secrets: map[string]secrets.Secret{"token": secrets.New("t")},
	}}
	manager, _, _ := signInFixture(t, kind)
	ctx := t.Context()

	for _, name := range []string{"den", "", ""} {
		flow, err := manager.Begin(ctx, accounts.KindSubsonic, signin.MethodPassword, passwordIn("nick"))
		require.NoError(t, err)

		_, _, err = manager.Add(ctx, accounts.KindSubsonic, name, flow)
		require.NoError(t, err)
	}

	all, err := manager.Accounts(ctx)
	require.NoError(t, err)

	names := make([]string, 0, len(all))
	for i := range all {
		names = append(names, all[i].Name)
	}

	assert.ElementsMatch(t, []string{"den", "Navidrome", "Navidrome-2"}, names)

	flow, err := manager.Begin(ctx, accounts.KindSubsonic, signin.MethodPassword, passwordIn("nick"))
	require.NoError(t, err)

	_, _, err = manager.Add(ctx, accounts.KindSubsonic, "DEN", flow)
	require.ErrorIs(t, err, accounts.ErrExists)
}

// TestManagerCheck covers checking a source with its stored credentials: a check of a kind that
// spends no credential reads the store without changing it, and one that renews its sign-in
// stores what replaces the credential it spent.
func TestManagerCheck(t *testing.T) {
	t.Parallel()

	kind := &fakeKind{err: nil, users: nil, checked: nil, found: signin.Result{
		Name: "Navidrome", URL: "https://music.example", Summary: "Navidrome 0.58",
		Secrets: map[string]secrets.Secret{"token": secrets.New("t")},
	}}
	manager, creds, _ := signInFixture(t, kind)
	ctx := t.Context()

	conn, _, err := addThrough(t, manager, signin.MethodPassword, passwordIn("nick"))
	require.NoError(t, err)

	kind.renew = secrets.New("renewed")

	found, err := manager.Check(ctx, conn.Key)
	require.NoError(t, err)
	assert.Equal(t, "Navidrome 0.58", found.Summary)
	assert.Equal(t, "t", creds.Items()["source/1/token"].Reveal(), "a check that spends nothing writes nothing")

	kind.decl.RenewsOnCheck = true

	_, err = manager.Check(ctx, conn.Key)
	require.NoError(t, err)
	assert.Equal(t, "renewed", creds.Items()["source/1/token"].Reveal(), "a renewing check keeps what it renewed")

	_, err = manager.Check(ctx, "subsonic:9")
	require.ErrorIs(t, err, accounts.ErrNoAccount)
}
