// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package accounts

import (
	"context"
	"net/http"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/secrets/secretstest"
	"github.com/nicholas-fedor/gofi/internal/signin"
)

// TestCheckURL covers the server addresses an edit accepts and the ones it refuses.
func TestCheckURL(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name, raw, want string
		err             error
	}{
		{name: "https", raw: "https://music.example", want: "https://music.example", err: nil},
		{name: "plain http with a path", raw: "http://10.0.0.2:4533/music", want: "http://10.0.0.2:4533/music", err: nil},
		{name: "surrounding space", raw: "  https://music.example  ", want: "https://music.example", err: nil},
		{name: "no scheme", raw: "music.example", want: "", err: ErrBadURL},
		{name: "another scheme", raw: "ftp://music.example", want: "", err: ErrBadURL},
		{name: "no host", raw: "https://", want: "", err: ErrBadURL},
		{name: "empty", raw: "", want: "", err: ErrBadURL},
		{name: "user and password", raw: "https://bob:pw@music.example", want: "", err: errURLSecrets},
		{name: "user", raw: "https://bob@music.example", want: "", err: errURLSecrets},
		{name: "query", raw: "https://music.example/?apiKey=k", want: "", err: errURLSecrets},
		{name: "empty query", raw: "https://music.example/?", want: "", err: errURLSecrets},
		{name: "fragment", raw: "https://music.example/#k", want: "", err: errURLSecrets},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got, err := checkURL(tc.raw)
			require.ErrorIs(t, err, tc.err)
			assert.Equal(t, tc.want, got)
		})
	}
}

// TestRename covers renaming a source, which keeps its ID and credentials and may change its own
// name's case. Rename refuses these names and changes nothing then:
//   - a name another source has in any case.
//   - a reserved name.
//   - a name outside the allowed form.
func TestRename(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	db, creds := openStore(t), secretstest.NewMemory()

	added, err := keepAccount(ctx, db, creds, navidrome(), map[string]secrets.Secret{"token": secrets.New("t0k3n")})
	require.NoError(t, err)

	other := navidrome()
	other.Name = "den"

	_, err = keepAccount(ctx, db, creds, other, nil)
	require.NoError(t, err)

	renamed, err := Rename(ctx, db, &added, "music")
	require.NoError(t, err)
	assert.Equal(t, "music", renamed.Name)
	assert.Equal(t, added.ID, renamed.ID)
	assert.Equal(t, added.Revision, renamed.Revision, "a new name leaves the library as it was")

	found, err := Find(ctx, db, "music")
	require.NoError(t, err)
	assert.Equal(t, added.ID, found.ID)
	assert.Equal(t, []string{"token"}, found.Fields)

	_, err = Find(ctx, db, "home")
	require.ErrorIs(t, err, ErrNoAccount)

	recased, err := Rename(ctx, db, &found, "Music")
	require.NoError(t, err, "a source may change its own name's case")
	assert.Equal(t, "Music", recased.Name)

	for _, bad := range []struct {
		name string
		err  error
	}{
		{name: "DEN", err: ErrExists},
		{name: "Local", err: ErrReservedName},
		{name: "two words", err: ErrBadName},
	} {
		require.ErrorIs(t, CheckRename(ctx, db, &recased, bad.name), bad.err, bad.name)

		_, err = Rename(ctx, db, &recased, bad.name)
		require.ErrorIs(t, err, bad.err, bad.name)
	}

	require.NoError(t, CheckRename(ctx, db, &recased, "music"))

	found, err = Find(ctx, db, "Music")
	require.NoError(t, err)
	assert.Equal(t, "Music", found.Name, "a refused rename changes nothing")

	token, err := creds.Get(ctx, secrets.Item(added.ID, "token"))
	require.NoError(t, err)
	assert.Equal(t, "t0k3n", token.Reveal())

	gone := found
	gone.ID = found.ID + 100

	_, err = Rename(ctx, db, &gone, "elsewhere")
	require.ErrorIs(t, err, ErrNoAccount)
}

// TestUpdate covers recording a server's new address, user, and details, which keeps its ID, name,
// and credentials. It also covers refusing an address that the server clients reject, or a source
// that has been removed.
func TestUpdate(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	db, creds := openStore(t), secretstest.NewMemory()

	added, err := keepAccount(ctx, db, creds, navidrome(), map[string]secrets.Secret{"token": secrets.New("t0k3n")})
	require.NoError(t, err)

	moved := added
	moved.URL, moved.User, moved.Extra = " https://music2.example ", "other", map[string]string{"userId": "u2"}

	updated, err := update(ctx, db, &moved)
	require.NoError(t, err)
	assert.Equal(t, "https://music2.example", updated.URL)
	assert.Equal(t, "other", updated.User)
	assert.Equal(t, added.Revision+1, updated.Revision)

	found, err := Find(ctx, db, "home")
	require.NoError(t, err)
	assert.Equal(t, added.ID, found.ID)
	assert.Equal(t, "https://music2.example", found.URL)
	assert.Equal(t, "other", found.User)
	assert.Equal(t, "u2", found.Extra["userId"], "the details are recorded")
	assert.Equal(t, updated.Revision, found.Revision)
	assert.Equal(t, "navidrome", found.Server)
	assert.Equal(t, []string{"token"}, found.Fields)

	bad := found
	bad.URL = "music.example"

	_, err = update(ctx, db, &bad)
	require.ErrorIs(t, err, ErrBadURL)

	gone := found
	gone.ID = found.ID + 100

	_, err = update(ctx, db, &gone)
	require.ErrorIs(t, err, ErrNoAccount)

	found, err = Find(ctx, db, "home")
	require.NoError(t, err)
	assert.Equal(t, "https://music2.example", found.URL, "a refused update changes nothing")
}

// TestRevise covers recording an edit through a kind:
//   - an edit that changes nothing.
//   - a new address that keeps the user and the credentials once the kind accepts them, with the details the
//     check found.
//   - a refused check and an address that holds credentials, which change nothing.
//   - a new password, which signs in again and stores what the sign-in found.
func TestRevise(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	db, creds := openStore(t), secretstest.NewMemory()
	kind := &fakeKind{err: nil, users: nil, checked: nil, found: signin.Result{}}

	added, err := keepAccount(ctx, db, creds, navidrome(), map[string]secrets.Secret{"token": secrets.New("t0k3n")})
	require.NoError(t, err)

	same := &signin.Inputs{Text: map[string]string{signin.FieldURL: added.URL, signin.FieldUser: "nick"}, Secrets: nil}

	unchanged, err := Revise(ctx, db, creds, kind, &added, signin.FieldPassword, same, nil)
	require.NoError(t, err)
	assert.Equal(t, added, unchanged)
	assert.Empty(t, kind.checked, "an edit that changes nothing sends nothing")

	kind.found.Extra = map[string]string{"userId": "u2"}
	moved := &signin.Inputs{Text: map[string]string{signin.FieldURL: " https://moved.example "}, Secrets: nil}

	revised, err := Revise(ctx, db, creds, kind, &added, signin.FieldPassword, moved, nil)
	require.NoError(t, err)
	assert.Equal(t, "https://moved.example", revised.URL)
	assert.Equal(t, "nick", revised.User)
	assert.Equal(t, "u2", revised.Extra["userId"])
	require.Len(t, kind.checked, 1)
	assert.Equal(t, "https://moved.example", kind.checked[0].URL, "the kind checks the new address")

	kind.err = errRefused
	elsewhere := &signin.Inputs{Text: map[string]string{signin.FieldURL: "https://elsewhere.example"}, Secrets: nil}

	_, err = Revise(ctx, db, creds, kind, &revised, signin.FieldPassword, elsewhere, nil)
	require.ErrorIs(t, err, errRefused)

	kind.err = nil
	leaky := &signin.Inputs{Text: map[string]string{signin.FieldURL: "https://nick:pw@music.example"}, Secrets: nil}

	_, err = Revise(ctx, db, creds, kind, &revised, signin.FieldPassword, leaky, nil)
	require.ErrorIs(t, err, errURLSecrets)

	found, err := Find(ctx, db, "home")
	require.NoError(t, err)
	assert.Equal(t, "https://moved.example", found.URL, "a refused edit changes nothing")

	kind.found = signin.Result{
		Secrets: map[string]secrets.Secret{"token": secrets.New("n3w")}, Extra: nil, Name: "", URL: found.URL,
		User: "other", Software: "", Summary: "", Albums: 0,
	}
	given := passwordIn("other")
	given.Secrets = map[string]secrets.Secret{signin.FieldPassword: secrets.New("pw")}

	again, err := Revise(ctx, db, creds, kind, &found, signin.FieldPassword, given, nil)
	require.NoError(t, err)
	assert.Equal(t, added.ID, again.ID)
	assert.Equal(t, "other", again.User)

	token, err := creds.Get(ctx, secrets.Item(added.ID, "token"))
	require.NoError(t, err)
	assert.Equal(t, "n3w", token.Reveal())
}

// detailKind is a kind whose edits change an account's details alone.
type detailKind struct {
	*fakeKind
}

// Revise returns the account with the mode the edit gives as its details.
//
// Parameters:
//   - acct: the account.
//   - in: what the edit gives.
//
// Returns:
//   - Account: the account after the edit.
//   - error: nil.
func (detailKind) Revise(acct *Account, in *signin.Inputs) (Account, error) {
	edited := *acct
	edited.Extra = map[string]string{"mode": in.Text["mode"]}

	return edited, nil
}

// TestReviseDetails covers an edit that changes an account's details alone, which records them with
// no sign-in.
func TestReviseDetails(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	db, creds := openStore(t), secretstest.NewMemory()
	kind := detailKind{fakeKind: &fakeKind{err: errRefused, users: nil, checked: nil, found: signin.Result{}}}

	added, err := keepAccount(ctx, db, creds, navidrome(), map[string]secrets.Secret{"token": secrets.New("t0k3n")})
	require.NoError(t, err)

	cookies := &signin.Inputs{Text: map[string]string{"mode": "cookies"}, Secrets: nil}

	revised, err := Revise(ctx, db, creds, kind, &added, signin.FieldPassword, cookies, nil)
	require.NoError(t, err)
	assert.Equal(t, map[string]string{"mode": "cookies"}, revised.Extra)
	assert.Empty(t, kind.checked, "an edit of the details signs in nowhere")

	found, err := Find(ctx, db, added.Name)
	require.NoError(t, err)
	assert.Equal(t, revised.Extra, found.Extra)
	assert.Equal(t, added.URL, found.URL)
}

// slowKind is a kind whose server takes 5 seconds to check an account.
type slowKind struct {
	*fakeKind
}

// Check waits 5 seconds and finds what the fake kind finds.
//
// Parameters:
//   - ctx: bounds the check.
//   - acct: the account.
//   - stored: its credentials.
//   - creds: the secrets store.
//   - client: the HTTP client.
//
// Returns:
//   - signin.Result: what the fake kind finds.
//   - error: its error.
func (k slowKind) Check(
	ctx context.Context, acct *Account, stored map[string]secrets.Secret, creds secrets.Store, client *http.Client,
) (signin.Result, error) {
	time.Sleep(5 * time.Second)

	return k.fakeKind.Check(ctx, acct, stored, creds, client)
}

// TestLibrarySinceAfterCheck covers an edit to another user of a server that takes 5 seconds to answer. The
// other user's library begins at the answer because the source plays the first user's until then.
func TestLibrarySinceAfterCheck(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		ctx := t.Context()
		db, creds := openStore(t), secretstest.NewMemory()
		kind := slowKind{fakeKind: &fakeKind{err: nil, users: nil, checked: nil, found: signin.Result{}}}

		acct, err := keepAccount(ctx, db, creds, navidrome(), map[string]secrets.Secret{"token": secrets.New("t0k3n")})
		require.NoError(t, err)

		answered := time.Now().Add(5 * time.Second)

		edited, err := Revise(ctx, db, creds, kind, &acct, signin.FieldPassword, passwordIn("other"), nil)
		require.NoError(t, err)
		assert.Equal(t, answered.Unix(), edited.Since.Unix())
	})
}

// TestLibrarySince covers when an account's library is taken to begin.
//
// An edit to another address and a new sign-in as the same user leave the time as it was. An edit or a new
// sign-in as another user sets it, and the account keeps it after an edit that changes neither.
func TestLibrarySince(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	db, creds := openStore(t), secretstest.NewMemory()
	kind := &fakeKind{err: nil, users: nil, checked: nil, found: signin.Result{}}

	acct, err := keepAccount(ctx, db, creds, navidrome(), map[string]secrets.Secret{"token": secrets.New("t0k3n")})
	require.NoError(t, err)

	// readdress edits the account to an address.
	readdress := func(rawURL string) {
		in := &signin.Inputs{Text: map[string]string{signin.FieldURL: rawURL}, Secrets: nil}

		acct, err = Revise(ctx, db, creds, kind, &acct, signin.FieldPassword, in, nil)
		require.NoError(t, err)
	}

	// signInAs signs in to the account again as a user.
	signInAs := func(user string) {
		acct, err = RecordAgain(ctx, db, creds, kind, &acct, &signin.Result{
			Secrets: map[string]secrets.Secret{"token": secrets.New("n3w")}, Extra: nil, Name: "", URL: acct.URL,
			User: user, Software: "", Summary: "", Albums: 0,
		})
		require.NoError(t, err)
	}

	readdress("https://moved.example")
	signInAs(acct.User)
	assert.True(t, acct.Since.IsZero(), "the same user's library")

	began := time.Now().Truncate(time.Second)

	signInAs("other")
	assert.False(t, acct.Since.Before(began), "another user's library begins at the sign-in")

	since := acct.Since

	readdress("https://moved-again.example")
	assert.Equal(t, since, acct.Since)

	found, err := Find(ctx, db, acct.Name)
	require.NoError(t, err)
	assert.Equal(t, since, found.Since)
}
