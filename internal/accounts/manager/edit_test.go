// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package manager

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/signin"
)

// TestManagerApply covers an edit that records the kind's part and renames the account. It
// covers an edit that keeps the name. It also covers the refusals, which change nothing:
//   - a name another source has.
//   - a name gofi keeps.
//   - a failing update.
//   - a key no source has.
func TestManagerApply(t *testing.T) {
	t.Parallel()

	f := newManagerFixture(t)
	ctx := t.Context()
	moved := func(_ secrets.Store, acct *accounts.Account) (accounts.Account, error) {
		return accounts.Readdress(acct, &signin.Inputs{
			Text: map[string]string{signin.FieldURL: "https://moved.home.lan"}, Secrets: nil,
		})
	}

	edited, err := f.manager.apply(ctx, f.navidrome, "Home", nil, moved)
	require.NoError(t, err)
	assert.Equal(t, "Home", edited.Name)
	assert.Equal(t, "https://moved.home.lan", edited.URL)
	assert.Equal(t, f.navidrome, edited.Key(), "the key stays")

	same, err := f.manager.apply(ctx, f.navidrome, "Home", nil, keep)
	require.NoError(t, err)
	assert.Equal(t, "Home", same.Name)

	_, err = f.manager.apply(ctx, f.navidrome, "Jellyfin", nil, keep)
	require.ErrorIs(t, err, accounts.ErrExists)

	_, err = f.manager.apply(ctx, f.navidrome, accounts.LocalName, nil, keep)
	require.ErrorIs(t, err, accounts.ErrReservedName)

	_, err = f.manager.apply(ctx, f.navidrome, "Other", nil, func(secrets.Store, *accounts.Account) (accounts.Account, error) {
		return accounts.Account{}, errRefused
	})
	require.ErrorIs(t, err, errRefused)

	_, err = f.manager.apply(ctx, "plex:9", "Other", nil, keep)
	require.ErrorIs(t, err, accounts.ErrNoAccount)

	acct, err := f.manager.ByKey(ctx, f.navidrome)
	require.NoError(t, err)
	assert.Equal(t, "Home", acct.Name, "a failed edit renames nothing")
}

// TestManagerRebuild covers an edit that builds the server again, which plays under its key. It
// covers an edit that only renames the server, which keeps the credentials. It also covers the
// refusals of a bad name and of no secrets store.
func TestManagerRebuild(t *testing.T) {
	t.Parallel()

	f := newManagerFixture(t)
	ctx := t.Context()

	conn, err := f.manager.rebuild(ctx, f.jellyfin, "Den", keep)
	require.NoError(t, err)
	require.NoError(t, conn.Err)
	assert.Equal(t, "Den", conn.Name)
	assert.True(t, plays(f.registry, f.jellyfin), "the server plays again")

	renamed, err := f.manager.rebuild(ctx, f.jellyfin, "Attic", keep)
	require.NoError(t, err)
	assert.Equal(t, "Attic", renamed.Name)
	assert.Equal(t, f.jellyfin, renamed.Key)
	assert.Equal(t, []string{"Den=t", "Attic=t"}, f.opened)

	_, err = f.manager.rebuild(ctx, f.jellyfin, "no spaces", keep)
	require.ErrorIs(t, err, accounts.ErrBadName)

	f.manager.creds = secrets.NewHolder(nil, nil, nil)

	_, err = f.manager.rebuild(ctx, f.jellyfin, "Upstairs", keep)
	require.ErrorIs(t, err, secrets.ErrNotOpen)
}

// TestManagerRename covers a rename that opens no secrets store and builds no new server, as the
// SoundCloud rename does. It also covers a name another source has.
func TestManagerRename(t *testing.T) {
	t.Parallel()

	f := newManagerFixture(t)
	ctx := t.Context()
	enlistAll(t, f)

	before, err := f.registry.Lookup(f.navidrome)
	require.NoError(t, err)

	f.manager.creds = secrets.NewHolder(nil, nil, nil)
	opened := len(f.opened)

	renamed, err := f.manager.Rename(ctx, f.navidrome, "work")
	require.NoError(t, err)
	assert.Equal(t, "work", renamed.Name)
	assert.Len(t, f.opened, opened, "nothing is built again")
	assert.Equal(t, "work", listed(t, f.registry, f.navidrome).Name, "the registry lists the new name")

	after, err := f.registry.Lookup(f.navidrome)
	require.NoError(t, err)
	assert.Equal(t, before, after, "the source plays on as it was")

	_, err = f.manager.Rename(ctx, f.navidrome, "Jellyfin")
	require.ErrorIs(t, err, accounts.ErrExists)
}

// TestManagerSignInAgain covers storing what a sign-in again found for a server, which keeps its
// ID and builds it again. It also covers the refusals:
//   - a failed sign-in.
//   - a key no server has.
//   - no secrets store.
func TestManagerSignInAgain(t *testing.T) {
	t.Parallel()

	f := newManagerFixture(t)
	ctx := t.Context()
	fresh := func() signin.Flow {
		return signin.Once(func(context.Context) (signin.Result, error) {
			return signin.Result{
				Secrets: map[string]secrets.Secret{"token": secrets.New("new")}, Extra: nil, Name: "",
				URL: "https://music.home.lan", User: "nick", Software: "", Summary: "", Albums: signin.UnknownCount,
			}, nil
		})
	}

	conn, err := f.manager.SignInAgain(ctx, f.navidrome, fresh())
	require.NoError(t, err)
	require.NoError(t, conn.Err)
	assert.Equal(t, f.navidrome, conn.Key)
	assert.Equal(t, []string{"Navidrome=new"}, f.opened)

	_, err = f.manager.SignInAgain(ctx, f.navidrome, signin.Once(func(context.Context) (signin.Result, error) {
		return signin.Result{}, errRefused
	}))
	require.ErrorIs(t, err, errRefused)

	_, err = f.manager.SignInAgain(ctx, "plex:9", fresh())
	require.ErrorIs(t, err, accounts.ErrNoAccount)

	f.manager.creds = secrets.NewHolder(nil, nil, nil)

	_, err = f.manager.SignInAgain(ctx, f.navidrome, fresh())
	require.ErrorIs(t, err, secrets.ErrNotOpen)
}

// TestManagerPlanEdit covers planning an edit through the source's kind: the kind refuses what it
// cannot take, an edit that keeps the sign-in revises, and one that asks to sign in again names
// the method. A source no one has is refused.
func TestManagerPlanEdit(t *testing.T) {
	t.Parallel()

	kind := &fakeKind{err: nil, users: nil, checked: nil, found: signin.Result{
		Name: "Navidrome", URL: "https://music.example", Secrets: map[string]secrets.Secret{"token": secrets.New("t")},
	}, plan: accounts.EditPlan{SignIn: "", Method: signin.MethodPassword, Forget: nil}}
	manager, _, _ := signInFixture(t, kind)
	ctx := t.Context()

	conn, _, err := addThrough(t, manager, signin.MethodPassword, passwordIn("nick"))
	require.NoError(t, err)

	none := signin.Inputs{Text: nil, Secrets: nil}
	again := signin.Inputs{Text: nil, Secrets: nil, SignInAgain: true}

	plan, err := manager.PlanEdit(ctx, conn.Key, &none)
	require.NoError(t, err)
	assert.Equal(t, accounts.EditPlan{SignIn: "", Method: signin.MethodPassword, Forget: nil}, plan)

	plan, err = manager.PlanEdit(ctx, conn.Key, &again)
	require.NoError(t, err)
	assert.Equal(t, signin.MethodPassword, plan.SignIn)

	kind.refuse = errRefused
	_, err = manager.PlanEdit(ctx, conn.Key, &none)
	require.ErrorIs(t, err, errRefused)

	_, err = manager.PlanEdit(ctx, "subsonic:9", &none)
	require.ErrorIs(t, err, accounts.ErrNoAccount)
}

// TestManagerEditForgets covers an edit whose plan forgets credentials: the fields leave the
// secrets store and the record, and the source keeps the rest of what it stores.
func TestManagerEditForgets(t *testing.T) {
	t.Parallel()

	kind := &fakeKind{err: nil, users: nil, checked: nil, found: signin.Result{
		Name: "Navidrome", URL: "https://music.example",
		Secrets: map[string]secrets.Secret{"token": secrets.New("t"), "salt": secrets.New("s")},
	}}
	manager, creds, _ := signInFixture(t, kind)
	ctx := t.Context()

	conn, _, err := addThrough(t, manager, signin.MethodPassword, passwordIn("nick"))
	require.NoError(t, err)

	kind.plan = accounts.EditPlan{SignIn: "", Method: signin.MethodPassword, Forget: []string{"token"}}

	_, err = manager.Edit(ctx, conn.Key, "Navidrome", signin.MethodPassword, &signin.Inputs{Text: nil, Secrets: nil})
	require.NoError(t, err)

	acct, err := manager.ByKey(ctx, conn.Key)
	require.NoError(t, err)
	assert.Equal(t, []string{"salt"}, acct.Fields)
	assert.NotContains(t, creds.Items(), "source/1/token")
	assert.Equal(t, "s", creds.Items()["source/1/salt"].Reveal())
}
