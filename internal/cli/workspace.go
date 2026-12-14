package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"time"

	"github.com/Ali-Nasir-01/Heimdall/internal/local"
	"github.com/spf13/cobra"
)

func workspaceCommand(out io.Writer) *cobra.Command {
	command := &cobra.Command{Use: "workspace", Short: "Create and inspect isolated Git worktrees"}
	var jsonOut bool
	create := &cobra.Command{Use: "create [REPO]", Short: "Create a detached worktree from committed HEAD", Args: cobra.MaximumNArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		ctx, cancel := context.WithTimeout(cmd.Context(), 2*time.Minute)
		defer cancel()
		manager, err := local.DiscoverWorktrees()
		if err != nil {
			return exitError{1, err}
		}
		repo := "."
		if len(args) == 1 {
			repo = args[0]
		}
		p, err := manager.Create(ctx, repo)
		if err != nil {
			return exitError{1, err}
		}
		if jsonOut {
			return json.NewEncoder(out).Encode(p)
		}
		_, err = fmt.Fprintf(out, "Workspace: %s\nBase: %s\n", p.Path, p.Base)
		return err
	}}
	create.Flags().BoolVar(&jsonOut, "json", false, "write workspace metadata to stdout as JSON")
	command.AddCommand(create, &cobra.Command{Use: "diff PATH", Short: "Show changes against the workspace's original commit", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		ctx, cancel := context.WithTimeout(cmd.Context(), 2*time.Minute)
		defer cancel()
		manager, err := local.DiscoverWorktrees()
		if err != nil {
			return exitError{1, err}
		}
		diff, err := manager.Diff(ctx, args[0])
		if err != nil {
			return exitError{1, err}
		}
		_, err = fmt.Fprint(out, diff)
		return err
	}})
	return command
}
