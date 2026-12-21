// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package steps takes the steps of a source's sign-in on the terminal for the source commands.
//
// It asks for the secrets a sign-in method declares, shows each prompt as the kind's command words
// it, waits for the user's approval as long as the prompt allows, and reads an address the user
// pastes.
package steps
