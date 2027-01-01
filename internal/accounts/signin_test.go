// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package accounts

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// errRefused is the refusal of the fake kind and of the edits the tests refuse.
var errRefused = errors.New("refused")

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
func (k *fakeKind) Begin(
	_ context.Context, method string, in *signin.Inputs, _ *Account, _ secrets.Store, _ *http.Client,
) (signin.Flow, error) {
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
	_ context.Context, acct *Account, _ map[string]secrets.Secret, _ secrets.Store, _ *http.Client,
) (signin.Result, error) {
	k.checked = append(k.checked, *acct)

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
//   - error: as [Readdress] returns.
func (*fakeKind) Revise(acct *Account, in *signin.Inputs) (Account, error) {
	return Readdress(acct, in)
}

// Connect builds no server.
//
// Parameters:
//   - acct: the account.
//
// Returns:
//   - source.Connection: the source, which fails with the refusal.
func (*fakeKind) Connect(_ context.Context, acct *Account, _ secrets.Store, _ *http.Client) source.Connection {
	return Served(acct, "", nil, nil, errRefused)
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

// Declaration declares nothing beyond the kind's name.
//
// Returns:
//   - Declaration: the declaration.
func (*fakeKind) Declaration() Declaration {
	return Declaration{Name: "fake"}
}

// MethodOf tells no methods apart.
//
// Returns:
//   - string: "".
func (*fakeKind) MethodOf(*Account) string {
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
func (*fakeKind) Summary(acct *Account) (string, error) {
	return acct.Summary(), nil
}

// CheckEdit takes every edit.
//
// Returns:
//   - error: nil.
func (*fakeKind) CheckEdit(*Account, *signin.Inputs) error {
	return nil
}

// PlanEdit plans an edit that revises the account with no sign-in.
//
// Returns:
//   - EditPlan: the plan.
//   - error: nil.
func (*fakeKind) PlanEdit(*Account, *signin.Inputs) (EditPlan, error) {
	return EditPlan{}, nil
}

// SameLibrary reports whether the account's user is the same.
//
// Parameters:
//   - before: the account before.
//   - after: the account after.
//
// Returns:
//   - bool: whether the users are equal.
func (*fakeKind) SameLibrary(before, after *Account) bool {
	return before.User == after.User
}

// TestFinishing covers the work after an approval, which goes on after the wait is canceled,
// bounded by its own deadline, and ends once released.
func TestFinishing(t *testing.T) {
	t.Parallel()

	wait, stop := context.WithCancel(t.Context())
	stop()

	ctx, cancel := Finishing(wait)

	require.NoError(t, ctx.Err(), "a canceled wait leaves the work running")

	deadline, ok := ctx.Deadline()
	require.True(t, ok)
	assert.WithinDuration(t, time.Now().Add(finishTimeout), deadline, time.Minute)

	cancel()
	assert.ErrorIs(t, ctx.Err(), context.Canceled)
}

// TestSameDetail covers comparing a detail of an account before and after an edit. One that is not known on
// either side counts as the same.
func TestSameDetail(t *testing.T) {
	t.Parallel()

	tests := []struct {
		// name names the case.
		name string
		// before is the detail before the edit.
		before string
		// after is the detail after it.
		after string
		// want is whether the detail is the same.
		want bool
	}{
		{name: "the same", before: "u1", after: "u1", want: true},
		{name: "another", before: "u1", after: "u2", want: false},
		{name: "not known before", before: "", after: "u2", want: true},
		{name: "not known after", before: "u1", after: "", want: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			before := Account{Extra: map[string]string{"userId": tt.before}}
			after := Account{Extra: map[string]string{"userId": tt.after}}

			assert.Equal(t, tt.want, SameDetail(&before, &after, "userId"))
		})
	}
}
