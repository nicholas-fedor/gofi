// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package version

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/nicholas-fedor/gofi/internal/build"
)

// printer writes one form of the binary's description.
type printer func(out io.Writer, info build.Info) error

// printDefault writes the one-line description, such as gofi v1.2.3 (abc123).
//
// Parameters:
//   - out: where the output goes.
//   - info: the binary's description.
//
// Returns:
//   - error: the write failure.
func printDefault(out io.Writer, info build.Info) error {
	_, err := io.WriteString(out, info.String()+"\n")
	if err != nil {
		return fmt.Errorf("write default output: %w", err)
	}

	return nil
}

// printVerbose writes one aligned line per known field.
//
// Parameters:
//   - out: where the output goes.
//   - info: the binary's description.
//
// Returns:
//   - error: the write failure.
func printVerbose(out io.Writer, info build.Info) error {
	lines := []string{
		"name:      " + info.Name,
		"version:   " + info.Version,
	}

	if info.CommitSHA != "" {
		lines = append(lines, "commitSha: "+info.CommitSHA)
	}

	if info.BuildTime != "" {
		lines = append(lines, "buildTime: "+info.BuildTime)
	}

	lines = append(lines,
		"goVersion: "+info.GoVersion,
		"os:        "+info.OS,
		"arch:      "+info.Arch,
	)

	_, err := io.WriteString(out, strings.Join(lines, "\n")+"\n")
	if err != nil {
		return fmt.Errorf("write verbose output: %w", err)
	}

	return nil
}

// printJSON writes the description as indented JSON.
//
// Parameters:
//   - out: where the output goes.
//   - info: the binary's description.
//
// Returns:
//   - error: the encode or write failure.
func printJSON(out io.Writer, info build.Info) error {
	enc := json.NewEncoder(out)
	enc.SetIndent("", "  ")

	err := enc.Encode(info)
	if err != nil {
		return fmt.Errorf("encode json: %w", err)
	}

	return nil
}
