// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package ipc

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestErrorText covers an error response reading as its message and code.
func TestErrorText(t *testing.T) {
	t.Parallel()

	err := &Error{Message: "expected hello", Code: CodeProtocol}
	assert.EqualError(t, err, "expected hello (code 2)")
}
