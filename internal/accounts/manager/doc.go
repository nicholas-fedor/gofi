// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package manager adds, edits, checks, and removes the sources the user added, for both frontends.
// It signs in through each source's accounts.Kind, keeps the records and credentials through the
// accounts package, and lists each source it changes in the running gofi's registry.
package manager
