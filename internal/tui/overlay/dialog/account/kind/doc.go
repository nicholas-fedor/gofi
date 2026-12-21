// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package kind declares the account dialog for each kind of source it serves:
//   - its title and width.
//   - the sign-in methods it offers with their fields and copy.
//   - the code a method waits on.
//   - the failures it words in its own copy.
//
// A kind takes from the accounts manager what the kind declares of itself, such as its pages and
// its edit rules, and keeps none of those rules.
package kind
