// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package keyring

// PickedMsg asks the TUI to carry out the No keyring available dialog's choice for its flow.
type PickedMsg[F any] struct {
	// Flow is the flow that waits for the store.
	Flow F
	// Choice is the control of the choice picked: [FileControl], [RetryControl] or
	// [SkipControl].
	Choice int
}
