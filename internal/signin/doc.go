// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package signin is the vocabulary of signing in to a source, which every kind of source and
// every caller share. A caller passes a kind the [Inputs] the user gave for one of its sign-in
// methods, and the kind returns a [Flow]. The caller takes the flow's steps until [Done], which
// has the [Result]. The result is what to store of the account with its credentials, and what
// to show of it.
package signin
