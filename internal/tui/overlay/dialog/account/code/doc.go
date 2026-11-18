// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package code is the step of the account dialog that waits for a code to be approved.
//
// It holds the sign-in, the code it shows and how long the code stays valid, runs the wait for
// approval under a context of its own, and draws the code under the method's fields or alone, under
// the line that names the page to enter it on.
package code
