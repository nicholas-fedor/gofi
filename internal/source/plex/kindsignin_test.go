// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package plex

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source/plex/tv"
)

// TestKindDeclaration covers what a Plex server tells the frontends: an edit that renames and can
// link again, the page its code is entered at, and the credential items a sign-in keeps, whose
// names must never change so the stored tokens stay readable.
func TestKindDeclaration(t *testing.T) {
	t.Parallel()

	decl := Kind{}.Declaration()

	assert.Equal(t, accounts.KindPlex, decl.Name)
	assert.Equal(t, "Plex", decl.Label)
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

// TestKindEdits covers a Plex edit: a rename alone, or a link again with a code.
func TestKindEdits(t *testing.T) {
	t.Parallel()

	kind := Kind{}
	acct := accounts.Account{Kind: accounts.KindPlex, URL: "https://10.0.0.2:32400", User: "nick"}
	none := signin.Inputs{Text: nil, Secrets: nil}

	require.NoError(t, kind.Ready(t.Context()))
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
