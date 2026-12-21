// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package terminal

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestRouterKeeps covers what is delivered while no program runs. It is kept in order and handed
// to the next program as it attaches. After that, a delivery goes to that program at once.
func TestRouterKeeps(t *testing.T) {
	t.Parallel()

	route := newRouter()

	route.deliver(firstMsg{})
	route.deliver(noteMsg{text: "10"})
	route.deliver(noteMsg{text: "90"})
	route.deliver(secondMsg{})

	var sent []tea.Msg

	kept := route.attach(func(msg tea.Msg) { sent = append(sent, msg) })
	assert.Equal(t, []tea.Msg{firstMsg{}, noteMsg{text: "10"}, noteMsg{text: "90"}, secondMsg{}}, kept)

	route.deliver(firstMsg{})
	assert.Equal(t, []tea.Msg{firstMsg{}}, sent)

	route.detach()
	route.deliver(secondMsg{})
	assert.Equal(t, []tea.Msg{secondMsg{}}, route.attach(func(tea.Msg) {}))
}

// TestRouterRoute covers the results of commands:
//   - a result is the program's own while the program that started it runs.
//   - it goes to the program that runs now once that program has ended.
//   - it is kept while none runs.
//   - a quit or nothing is dropped.
//
// A batch's commands are routed for the program that started the batch.
func TestRouterRoute(t *testing.T) {
	t.Parallel()

	route := newRouter()
	route.attach(func(tea.Msg) { assert.Fail(t, "the first program takes its own results") })

	toFirst := route.wrap(func() tea.Msg { return firstMsg{} })
	quitFirst := route.wrap(tea.Quit)
	batch := route.wrap(tea.Batch(func() tea.Msg { return secondMsg{} }, func() tea.Msg { return nil }))

	assert.Equal(t, tea.Msg(firstMsg{}), toFirst())

	inner, ok := batch().(tea.BatchMsg)
	require.True(t, ok)
	require.Len(t, inner, 2)

	route.detach()

	assert.Nil(t, toFirst(), "a result after its program ended goes elsewhere")
	assert.Nil(t, quitFirst(), "a quit after its program ended is dropped")
	assert.Nil(t, inner[0]())
	assert.Nil(t, inner[1]())

	var sent []tea.Msg

	kept := route.attach(func(msg tea.Msg) { sent = append(sent, msg) })
	assert.Equal(t, []tea.Msg{firstMsg{}, secondMsg{}}, kept)

	assert.Nil(t, toFirst())
	assert.Equal(t, []tea.Msg{firstMsg{}}, sent, "the program that runs now takes it")
	assert.Nil(t, route.wrap(nil))
}

// TestRouted covers the model as a routed program runs it, which starts and draws as the model
// does. It takes messages as the model does, with its commands routed.
func TestRouted(t *testing.T) {
	t.Parallel()

	model := &fakeModel{}
	r := routed{model: model, route: newRouter()}
	r.route.attach(func(tea.Msg) {})

	require.NotNil(t, r.Init())
	assert.Equal(t, tea.Msg(firstMsg{}), r.Init()())

	next, cmd := r.Update(noteMsg{text: "hello"})
	assert.Equal(t, r, next)
	assert.Equal(t, []tea.Msg{noteMsg{text: "hello"}}, model.seen)
	assert.Equal(t, tea.Msg(secondMsg{}), cmd())
	assert.Equal(t, model.View().Content, r.View().Content)
}
