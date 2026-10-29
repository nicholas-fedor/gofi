// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package e2eenv gives a gofi built for the end-to-end tests the addresses of the fake services
// the tests run. It also gives the switches that build needs, such as playing into a null audio
// output.
//
// Only a build with the e2e tag reads the environment. A release build always gets the zero
// [Overrides], whatever the environment says, so no variable can point a released gofi at
// another server. The composition root and the command packages read the overrides and hand
// them to the packages they construct, which keep no test hooks of their own.
package e2eenv
