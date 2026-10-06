// Copyright (c) 2026 - Nicholas Fedor <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package metadata

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"
)

// PrintDefault writes the single-line version string to writer.
func PrintDefault(writer io.Writer) error {
	_, err := io.WriteString(writer, Name+" "+String()+"\n")
	if err != nil {
		return fmt.Errorf("write default output: %w", err)
	}

	return nil
}

// PrintVerbose writes multi-line detailed version info to writer.
func PrintVerbose(writer io.Writer) error {
	info := GetInfo()

	lines := []string{
		"name:      " + info.Name,
		"version:   " + info.Version,
	}
	if info.CommitSHA != emptyString {
		lines = append(lines, "commitSha: "+info.CommitSHA)
	}

	if info.BuildTime != emptyString {
		lines = append(lines, "buildTime: "+info.BuildTime)
	}

	lines = append(lines,
		"goVersion: "+info.GoVersion,
		"os:        "+info.OS,
		"arch:      "+info.Arch,
	)

	content := strings.Join(lines, "\n") + "\n"

	_, err := io.WriteString(writer, content)
	if err != nil {
		return fmt.Errorf("write verbose output: %w", err)
	}

	return nil
}

// PrintJSON writes version info as indented JSON to writer.
func PrintJSON(writer io.Writer) error {
	info := GetInfo()

	enc := json.NewEncoder(writer)
	enc.SetIndent("", "  ")

	err := enc.Encode(info)
	if err != nil {
		return fmt.Errorf("encode json: %w", err)
	}

	return nil
}
