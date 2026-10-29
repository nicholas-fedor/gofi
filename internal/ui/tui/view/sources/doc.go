// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package sources is the Sources view. It shows one card per source with its name, kind and
// status, its details, where its credentials are kept and its buttons. The remove dialog shows
// over the cards, and the add source menu hangs under the panel's Add source button. Its keys and
// clicks move between the cards and test a source. They put a source in search or leave it out,
// and remove it through the caller's admin. They ask the caller, by message, for the add source
// menu, for a source's sign-in flow and for a source's edit. The menu hands the caller the kind
// of source it picks.
package sources
