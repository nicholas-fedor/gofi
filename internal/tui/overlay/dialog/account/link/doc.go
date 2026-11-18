// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package link is the target of the account dialogs that link a scrobbling service, such as
// ListenBrainz.
//
// It starts and stores the service's sign-in through the linker the TUI hands it, which keeps the
// credentials in the secrets store.
package link
