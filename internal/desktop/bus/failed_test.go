// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package bus

import (
	"bytes"
	"errors"
	"testing"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
)

// TestFailed covers the answer to a failed method: the client reads that gofi could not do it,
// with none of the failure's detail, and the log keeps the detail and the method.
func TestFailed(t *testing.T) {
	t.Parallel()

	var logged bytes.Buffer

	log := zerolog.New(&logged)
	answer := Failed(errors.New("open /home/someone/secret.flac: broken"), "Next", &log)

	assert.Equal(t, FailedName, answer.Name)
	assert.Equal(t, []any{failedCopy}, answer.Body)
	assert.NotContains(t, answer.Error(), "secret")
	assert.Contains(t, logged.String(), "secret.flac")
	assert.Contains(t, logged.String(), `"method":"Next"`)
}
