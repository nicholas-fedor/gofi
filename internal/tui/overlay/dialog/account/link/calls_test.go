// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package link

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/account/kind"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/account/link/mocks"
)

// errRefused is the failure the test's linker refuses a sign-in with.
var errRefused = errors.New("refused")

// TestTargetSubmit covers a link through the target.
//
// The linker starts the sign-in to the service with the method and what the user gave, and stores
// it. The end has the dialog and the call's number, with the account linked or the failure. A link
// that succeeded asks to read the links again, and the target has the service's methods.
func TestTargetSubmit(t *testing.T) {
	t.Parallel()

	in := &signin.Inputs{Text: nil, Secrets: nil, SignInAgain: false}
	flow := signin.Once(nil)
	owner := new(int)

	linker := mocks.NewMockLinker(t)
	linker.EXPECT().Begin(mock.Anything, "service", "token", in).Return(flow, nil).Once()
	linker.EXPECT().Link(mock.Anything, "service", flow).Return("nick", nil).Once()
	linker.EXPECT().Begin(mock.Anything, "service", "token", in).Return(nil, errRefused).Once()

	methods := []signin.Method{{Name: "token", Label: "", Page: "", Redirect: "", Fields: nil}}
	service := mocks.NewMockService(t)
	service.EXPECT().Name().Return("service").Once()
	service.EXPECT().Methods().Return(methods).Once()

	target := Target(linker, service)
	assert.Equal(t, ask.LinkedMsg{}, target.Done)
	assert.Equal(t, methods, target.Methods)

	linked, ok := target.Submit(t.Context(), kind.Call{Owner: owner, Method: "token", Gen: 3}, in).(linkedMsg)
	require.True(t, ok)

	asked, gen := linked.Call()
	assert.Same(t, owner, asked)
	assert.Equal(t, uint64(3), gen)

	user, err := linked.End()
	require.NoError(t, err)
	assert.Equal(t, "nick", user)

	refused, ok := target.Submit(t.Context(), kind.Call{Owner: owner, Method: "token", Gen: 4}, in).(linkedMsg)
	require.True(t, ok)

	user, err = refused.End()
	require.ErrorIs(t, err, errRefused)
	assert.Empty(t, user)
}
