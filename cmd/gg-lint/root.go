package main

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/spf13/cobra"

	"github.com/cruffinoni/go-guidelines/internal/catalog"
)

// errThreshold signals that scan found findings at or above --fail-on. run
// maps it to exit code 1 without printing an additional error: the report
// itself, already written to stdout, explains the failure.
var errThreshold = errors.New("findings at or above the fail-on threshold")

// exitCode maps err to a process exit code, printing operational errors
// once on stderr.
func exitCode(stderr io.Writer, err error) int {
	switch {
	case err == nil:
		return 0
	case errors.Is(err, errThreshold):
		return 1
	default:
		fmt.Fprintf(stderr, "gg-lint: %v\n", err)
		return 2
	}
}

// refresher rewrites stale managed instruction blocks and returns the paths
// it rewrote.
type refresher func(ctx context.Context) ([]string, error)

// skipsRefresh reports whether cmd must not refresh instruction blocks:
// the harness commands manage blocks themselves, and shell completion runs
// on every keystroke.
func skipsRefresh(cmd *cobra.Command) bool {
	for c := cmd; c != nil; c = c.Parent() {
		switch c.Name() {
		case "harness", "sync-instructions", "completion",
			cobra.ShellCompRequestCmd, cobra.ShellCompNoDescRequestCmd:
			return true
		}
	}
	return false
}

// newRootCommand builds the gg-lint command tree over cat, writing to
// stdout and stderr; subcommands reach them through cmd.OutOrStdout and
// cmd.ErrOrStderr. Before every other subcommand runs, refresh brings
// existing instruction blocks up to date; it reports what it did on stderr
// and never fails the command. Subcommand errors are neither auto-printed
// nor auto-reported as usage, since run reports them once after mapping
// them to an exit code.
func newRootCommand(stdout, stderr io.Writer, cat *catalog.Catalog, refresh refresher) *cobra.Command {
	root := &cobra.Command{
		Use:           "gg-lint",
		Short:         "gg-lint lints Go code against the Go guidelines.",
		SilenceUsage:  true,
		SilenceErrors: true,
		PersistentPreRun: func(cmd *cobra.Command, _ []string) {
			if skipsRefresh(cmd) {
				return
			}
			paths, err := refresh(cmd.Context())
			for _, path := range paths {
				fmt.Fprintf(cmd.ErrOrStderr(), "gg-lint: refreshed instructions: %s\n", path)
			}
			if err != nil {
				fmt.Fprintf(cmd.ErrOrStderr(), "gg-lint: warning: %v\n", err)
			}
		},
	}
	root.SetOut(stdout)
	root.SetErr(stderr)
	root.AddCommand(
		newScanCommand(cat),
		newRulesCommand(cat),
		newHarnessCommand(),
		newLegacySyncCommand(),
		newUpdateCommand(),
		newVersionCommand(),
	)
	return root
}

// run executes args against root and maps the result to a process exit
// code: 0 for a clean run, 1 when scan finds findings at or above
// --fail-on, 2 for a usage or operational error, printed on root's stderr.
func run(ctx context.Context, root *cobra.Command, args []string) int {
	root.SetArgs(args)
	err := root.ExecuteContext(ctx)
	return exitCode(root.ErrOrStderr(), err)
}
