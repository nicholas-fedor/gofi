// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package call holds the calls an account dialog makes outside the update loop.
//
// An [Account] is what those calls act on. That is the source with a key, a new source of a kind,
// or the [kind.Target] of a kind that is no source.
//
// It decides which call of the [Accounts] answers each step of a dialog. The steps are a test, an
// add, a sign-in again, an edit, a rename, and the start and the finish of a sign-in that waits on
// the user.
//
// Each call delivers its outcome as a message that identifies the dialog that asked. The dialog can
// then drop the outcome of a call it stopped waiting for.
package call
