// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package accounts

import (
	"context"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/secrets/secretstest"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/signin"
)

// fakeKind signs in to a source of its own in one step, finding what the test says, and
// records the inputs of each sign-in and the accounts it checks.
type fakeKind struct {
	// err fails each sign-in and check when set.
	err error
	// found is what each sign-in and check finds.
	found signin.Result
	// users are the users each sign-in was given, in order.
	users []string
	// checked are the accounts each check signed in as, in order.
	checked []Account
}

// The fake is a kind the manager signs in to.
var _ Kind = (*fakeKind)(nil)

// Begin starts a sign-in of one step, refusing a method other than password.
//
// Parameters:
//   - method: the method.
//   - in: the inputs.
//
// Returns:
//   - signin.Flow: the flow.
//   - error: [signin.ErrUnknownMethod].
func (k *fakeKind) Begin(_ context.Context, method string, in *signin.Inputs, _ *http.Client) (signin.Flow, error) {
	if method != signin.FieldPassword {
		return nil, signin.ErrUnknownMethod
	}

	k.users = append(k.users, in.Text[signin.FieldUser])

	return signin.Once(func(context.Context) (signin.Result, error) { return k.found, k.err }), nil
}

// Check records the account and finds what the test says.
//
// Parameters:
//   - acct: the account.
//
// Returns:
//   - signin.Result: found.
//   - error: err.
func (k *fakeKind) Check(
	_ context.Context, acct *Account, _ map[string]secrets.Secret, _ *http.Client,
) (signin.Result, error) {
	k.checked = append(k.checked, *acct)

	return k.found, k.err
}

// signInFixture returns a manager whose kind subsonic is kind, over a fresh database, and the
// secrets store and the players it registers.
//
// Parameters:
//   - t: the test.
//   - kind: the kind.
//
// Returns:
//   - *Manager: the manager.
//   - *secretstest.Memory: the secrets store.
//   - recorder: the players registered.
func signInFixture(t *testing.T, kind Kind) (*Manager, *secretstest.Memory, recorder) {
	t.Helper()

	db, creds, registered := openStore(t), secretstest.NewMemory(), recorder{}
	var got []string

	opener := stubOpener(t, &got)
	manager := NewManager(&ManagerOptions{
		Registry: registered, Queue: nil, Creds: secrets.NewHolder(creds, nil, nil), HTTP: http.DefaultClient,
		DB: db, Settings: settings.New(db, settings.Builtin()),
		Connector: NewConnector(map[string]Opener{KindSubsonic: opener}),
		Kinds:     map[string]Kind{KindSubsonic: kind},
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

// TestManagerSignIn covers the manager's sign-ins through a kind: a test, which stores nothing,
// an add, which stores the account the sign-in found under a free name with its credentials and
// registers it, a second add of the same name, signing in again, which keeps the account's ID and
// stores the new address and credentials, a kind the manager does not know, and a method the kind
// does not offer.
func TestManagerSignIn(t *testing.T) {
	t.Parallel()

	kind := &fakeKind{err: nil, users: nil, checked: nil, found: signin.Result{
		Secrets: map[string]secrets.Secret{"token": secrets.New("t1")}, Extra: map[string]string{"userId": "u"},
		Name: "Navidrome", URL: "https://music.home.lan", User: "nick", Software: "navidrome", Summary: "Navidrome 0.58",
		Albums: 12,
	}}
	manager, creds, registered := signInFixture(t, kind)
	ctx := t.Context()

	tested, err := manager.Test(ctx, KindSubsonic, signin.FieldPassword, passwordIn("nick"))
	require.NoError(t, err)
	assert.Equal(t, 12, tested.Albums)
	assert.Empty(t, creds.Items(), "a test stores nothing")

	first, found, err := manager.Add(ctx, KindSubsonic, signin.FieldPassword, passwordIn("nick"))
	require.NoError(t, err)
	assert.Equal(t, "Navidrome 0.58", found.Summary)
	assert.Equal(t, "Navidrome", first.Acct.Name)
	assert.Equal(t, "navidrome", first.Acct.Server)
	assert.Equal(t, map[string]string{"userId": "u"}, first.Acct.Extra)
	assert.Contains(t, registered, first.Acct.Key())
	assert.Len(t, creds.Items(), 1)

	second, _, err := manager.Add(ctx, KindSubsonic, signin.FieldPassword, passwordIn("nick"))
	require.NoError(t, err)
	assert.Equal(t, "Navidrome-2", second.Acct.Name)

	kind.found.URL, kind.found.Secrets = "https://moved.home.lan", map[string]secrets.Secret{"token": secrets.New("t2")}

	again, err := manager.SignInAgain(ctx, first.Acct.Key(), signin.FieldPassword, passwordIn("nick"))
	require.NoError(t, err)
	assert.Equal(t, first.Acct.ID, again.Acct.ID)
	assert.Equal(t, "https://moved.home.lan", again.Acct.URL)
	assert.Equal(t, "Navidrome", again.Acct.Name)

	_, err = manager.Test(ctx, "funkwhale", signin.FieldPassword, passwordIn("nick"))
	require.ErrorIs(t, err, ErrUnknownKind)

	_, _, err = manager.Add(ctx, KindSubsonic, "pin", passwordIn("nick"))
	require.ErrorIs(t, err, signin.ErrUnknownMethod)

	kind.err = errRefused

	_, _, err = manager.Add(ctx, KindSubsonic, signin.FieldPassword, passwordIn("nick"))
	require.ErrorIs(t, err, errRefused)

	all, err := List(ctx, manager.DB())
	require.NoError(t, err)
	assert.Len(t, all, 2, "a refused add stores nothing")
	assert.Equal(t, []string{"nick", "nick", "nick", "nick", "nick"}, kind.users)
}

// TestManagerAddClosed covers an add with no secrets store, which fails before the sign-in, so
// nothing reaches the service.
func TestManagerAddClosed(t *testing.T) {
	t.Parallel()

	kind := &fakeKind{err: nil, users: nil, checked: nil, found: signin.Result{}}
	db := openStore(t)
	manager := NewManager(&ManagerOptions{
		Registry: recorder{}, Queue: nil, Creds: secrets.NewHolder(nil, nil, nil), HTTP: http.DefaultClient,
		DB: db, Settings: settings.New(db, settings.Builtin()), Connector: NewConnector(nil),
		Kinds: map[string]Kind{KindSubsonic: kind},
	})

	_, _, err := manager.Add(t.Context(), KindSubsonic, signin.FieldPassword, passwordIn("nick"))
	require.ErrorIs(t, err, secrets.ErrNotOpen)
	assert.Empty(t, kind.users, "nothing signs in")
}

// TestManagerTestEdit covers testing an edit through a kind: one that gives a password signs in
// again and needs no secrets store, one that keeps the credentials checks them at the address
// and as the user the edit leaves, and the refusals: an address that holds credentials, a source
// no kind serves and a key no source has.
func TestManagerTestEdit(t *testing.T) {
	t.Parallel()

	kind := &fakeKind{err: nil, users: nil, checked: nil, found: signin.Result{Summary: "Navidrome 0.58"}}
	manager, creds, _ := signInFixture(t, kind)
	ctx := t.Context()

	added, err := Add(ctx, manager.DB(), creds, navidrome(), map[string]secrets.Secret{"token": secrets.New("t")})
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
	require.ErrorIs(t, err, ErrURLSecrets)

	_, err = manager.TestEdit(ctx, "subsonic:99", signin.FieldPassword, moved)
	require.ErrorIs(t, err, ErrNoAccount)

	other := navidrome()
	other.Kind, other.Name = KindPlex, "plex"

	plex, err := Add(ctx, manager.DB(), creds, other, nil)
	require.NoError(t, err)

	_, err = manager.TestEdit(ctx, plex.Key(), signin.FieldPassword, moved)
	require.ErrorIs(t, err, ErrUnknownKind)
	assert.Len(t, kind.checked, 1, "only the first edit that keeps the credentials was checked")
}
