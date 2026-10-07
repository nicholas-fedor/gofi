// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package config provides the CLI commands that read and change settings.
package config

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/spf13/cobra"

	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/flags/root"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/settingscli"
)

// action is a config subcommand body that runs with open settings.
type action func(ctx context.Context, out io.Writer, s *settings.Settings, args []string) error

// NewCommand creates the config command and its subcommands.
func NewCommand(rootFlags *root.Flags) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "config",
		Short: "Read and change settings",
		Args:  cobra.NoArgs,
	}

	cmd.AddCommand(
		&cobra.Command{
			Use:   "list",
			Short: "List every setting",
			Args:  cobra.NoArgs,
			RunE:  withSettings(rootFlags, listAction),
		},
		&cobra.Command{
			Use:   "get KEY",
			Short: "Print a setting",
			Args:  cobra.ExactArgs(1),
			RunE:  withSettings(rootFlags, getAction),
		},
		&cobra.Command{
			Use:   "set KEY VALUE...",
			Short: "Change a setting. Lists take one value per argument",
			Args:  cobra.MinimumNArgs(1),
			RunE:  withSettings(rootFlags, setAction),
		},
		&cobra.Command{
			Use:   "reset [KEY]",
			Short: "Restore a setting, or every setting, to its default",
			Args:  cobra.MaximumNArgs(1),
			RunE:  withSettings(rootFlags, resetAction),
		},
		&cobra.Command{
			Use:   "export [FILE]",
			Short: "Write settings as TOML to FILE or standard output",
			Args:  cobra.MaximumNArgs(1),
			RunE:  withSettings(rootFlags, exportAction),
		},
		&cobra.Command{
			Use:   "import FILE",
			Short: "Apply settings from a TOML file",
			Args:  cobra.ExactArgs(1),
			RunE:  withSettings(rootFlags, importAction),
		},
	)

	return cmd
}

// listAction prints every setting.
func listAction(ctx context.Context, out io.Writer, s *settings.Settings, _ []string) error {
	err := settingscli.List(ctx, out, s)
	if err != nil {
		return fmt.Errorf("config list: %w", err)
	}

	return nil
}

// getAction prints the setting named by args[0].
func getAction(ctx context.Context, out io.Writer, s *settings.Settings, args []string) error {
	err := settingscli.Get(ctx, out, s, args[0])
	if err != nil {
		return fmt.Errorf("config get: %w", err)
	}

	return nil
}

// setAction changes the setting named by args[0] to the remaining arguments.
func setAction(ctx context.Context, out io.Writer, s *settings.Settings, args []string) error {
	err := settingscli.Set(ctx, out, s, args[0], args[1:])
	if err != nil {
		return fmt.Errorf("config set: %w", err)
	}

	return nil
}

// resetAction restores the setting named by args[0], or every setting, to its default.
func resetAction(ctx context.Context, _ io.Writer, s *settings.Settings, args []string) error {
	err := s.Reset(ctx, firstOr(args, ""))
	if err != nil {
		return fmt.Errorf("config reset: %w", err)
	}

	return nil
}

// exportAction writes settings to the file named by args[0], or to standard output.
func exportAction(ctx context.Context, out io.Writer, s *settings.Settings, args []string) error {
	err := settingscli.Export(ctx, out, s, firstOr(args, ""))
	if err != nil {
		return fmt.Errorf("config export: %w", err)
	}

	return nil
}

// importAction applies settings from the file named by args[0].
func importAction(ctx context.Context, out io.Writer, s *settings.Settings, args []string) error {
	err := settingscli.Import(ctx, out, s, args[0])
	if err != nil {
		return fmt.Errorf("config import: %w", err)
	}

	return nil
}

// withSettings opens a session around run.
func withSettings(rootFlags *root.Flags, run action) func(*cobra.Command, []string) error {
	return func(cmd *cobra.Command, args []string) error {
		sess, err := session.Open(cmd.Context(), rootFlags.DataDir)
		if err != nil {
			return fmt.Errorf("config: %w", err)
		}

		return errors.Join(run(cmd.Context(), cmd.OutOrStdout(), sess.Settings, args), sess.Close())
	}
}

// firstOr returns args[0], or fallback when args is empty.
func firstOr(args []string, fallback string) string {
	if len(args) == 0 {
		return fallback
	}

	return args[0]
}
