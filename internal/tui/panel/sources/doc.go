// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package sources is the Sources view. Each source has a card with its name, kind, status, details,
// where its credentials are kept, and its buttons.
//
// The remove dialog shows over the cards, and the add source menu is drawn under the panel's Add
// source button.
//
// Its keys and clicks move between the cards and test a source. They put a source in search or
// leave it out, and remove it through the caller's accounts.
//
// They open the add source menu. A pick in the menu requests the add flow of the kind from the
// caller by message. They also ask for a source's sign-in flow and for a source's edit.
package sources
