// Package cli wires Heimdall workflows to the command line.
package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"strings"
	"time"

	"github.com/Ali-Nasir-01/Heimdall/internal/config"
	"github.com/Ali-Nasir-01/Heimdall/internal/demo"
	"github.com/Ali-Nasir-01/Heimdall/internal/local"
	"github.com/Ali-Nasir-01/Heimdall/internal/routing"
	"github.com/Ali-Nasir-01/Heimdall/internal/workflow"
	"github.com/spf13/cobra"
)

const version = "0.1.0"
const projectConfig = "heimdall.yaml"

type exitError struct {
	code int
	err  error
}

func (e exitError) Error() string { return e.err.Error() }
func (e exitError) Unwrap() error { return e.err }

func Main(ctx context.Context, args []string, out, errOut io.Writer) int {
	c := root(out, errOut)
	c.SetArgs(args)
	if err := c.ExecuteContext(ctx); err != nil {
		fmt.Fprintln(errOut, "heimdall:", err)
		switch {
		case errors.Is(err, context.Canceled):
			return 130
		case errors.Is(err, context.DeadlineExceeded):
			return 124
		}
		var e exitError
		if errors.As(err, &e) {
			return e.code
		}
		return 2
	}
	return 0
}
func root(out, errOut io.Writer) *cobra.Command {
	c := &cobra.Command{Use: "heimdall", Short: "Run coding workflows on your machine with an optional local model or cloud planner", SilenceErrors: true, SilenceUsage: true}
	c.CompletionOptions.DisableDefaultCmd = true
	c.SetOut(out)
	c.SetErr(errOut)
	var cfgPath string
	c.PersistentFlags().StringVar(&cfgPath, "config", "", "path to a Heimdall YAML file")
	c.AddCommand(&cobra.Command{Use: "version", Short: "Print version", Args: cobra.NoArgs, RunE: func(_ *cobra.Command, _ []string) error { _, e := fmt.Fprintln(out, "Heimdall "+version); return e }})
	c.AddCommand(&cobra.Command{Use: "init", Short: "Create a config without overwriting an existing file", Args: cobra.NoArgs, RunE: func(_ *cobra.Command, _ []string) error {
		path := cfgPath
		if path == "" {
			path = projectConfig
		}
		f, e := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if e != nil {
			return fmt.Errorf("create config: %w", e)
		}
		_, writeErr := f.Write(config.DefaultBytes())
		if e = errors.Join(writeErr, f.Close()); e != nil {
			return fmt.Errorf("write config: %w", e)
		}
		_, e = fmt.Fprintln(out, "Created "+path)
		return e
	}})
	cfg := &cobra.Command{Use: "config", Short: "Manage configuration"}
	cfg.AddCommand(&cobra.Command{Use: "validate", Short: "Validate the selected project configuration", Args: cobra.NoArgs, RunE: func(_ *cobra.Command, _ []string) error {
		path := cfgPath
		if path == "" {
			path = projectConfig
		}
		s, err := config.Load(path)
		if err != nil {
			return err
		}
		if _, _, err := s.Backends.Resolve(demo.Registry()); err != nil {
			return err
		}
		_, e := fmt.Fprintln(out, path+": valid")
		return e
	}})
	c.AddCommand(cfg)
	c.AddCommand(&cobra.Command{Use: "doctor", Short: "Check local Go and Git executables", Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, _ []string) error {
		ctx, cancel := context.WithTimeout(cmd.Context(), 10*time.Second)
		defer cancel()
		t, e := local.Discover(ctx)
		if e != nil {
			return exitError{1, e}
		}
		_, e = fmt.Fprintf(out, "Go: %s\nGit: %s\nMode: offline demo (no API keys needed)\n", t.Go, t.Git)
		return e
	}})
	c.AddCommand(workspaceCommand(out), planCommand(out))
	var dry, jsonOut bool
	run := &cobra.Command{Use: "run TASK", Short: "Run the deterministic Go greeting demo", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		if strings.TrimSpace(args[0]) == "" {
			return fmt.Errorf("task must not be empty")
		}
		task := workflow.Task{Description: args[0]}
		s, e := runConfig(cfgPath)
		if e != nil {
			return e
		}
		selection, backends, e := s.Backends.Resolve(demo.Registry())
		if e != nil {
			return e
		}
		if dry {
			if e := cmd.Context().Err(); e != nil {
				return e
			}
			steps := []string{"plan fixed greeting demo", "create isolated fixture", "implement", "run local verification", "review, correct and verify again"}
			if jsonOut {
				return json.NewEncoder(out).Encode(struct {
					Demo     bool              `json:"demo"`
					DryRun   bool              `json:"dry_run"`
					Steps    []string          `json:"steps"`
					Backends routing.Selection `json:"backends"`
				}{true, true, steps, selection})
			}
			_, e := fmt.Fprintf(out, "Offline demo dry run (no subprocesses or files created):\nBackends: planner=%s, implementer=%s, reviewer=%s\n- %s\n", selection.Planner, selection.Implementer, selection.Reviewer, strings.Join(steps, "\n- "))
			return e
		}
		ctx, cancel := context.WithTimeout(cmd.Context(), s.Workflow.Timeout)
		defer cancel()
		tools, e := local.Discover(ctx)
		if e != nil {
			return exitError{1, e}
		}
		var handler slog.Handler = slog.NewTextHandler(errOut, nil)
		if s.Logging.Format == "json" {
			handler = slog.NewJSONHandler(errOut, nil)
		}
		logger := slog.New(handler)
		engine := workflow.Engine{
			Planner: backends.Planner, Implementer: backends.Implementer, Reviewer: backends.Reviewer,
			Verifier: local.GoVerifier{Tools: tools, Commands: s.Verification.Commands}, Workspace: local.GitWorkspace{Tools: tools},
			Timeout: s.Workflow.Timeout, MaxReviewRetries: s.Workflow.MaxReviewRetries, MaxVerificationRetries: s.Workflow.MaxVerificationRetries,
			OnState: func(state workflow.State) { logger.Info("offline demo workflow", "state", state) },
		}
		res, runErr := engine.Run(ctx, task)
		res.Demo = true
		if jsonOut {
			e = json.NewEncoder(out).Encode(struct {
				workflow.Result
				Backends routing.Selection `json:"backends"`
			}{res, selection})
		} else {
			_, e = fmt.Fprintf(out, "Offline demo: %s\nPlan: %s\nReview retries: %d; verification retries: %d\n", res.State, res.Plan.Summary, res.ReviewRetries, res.VerificationRetries)
			if e == nil && res.Workspace != "" {
				_, e = fmt.Fprintln(out, "Fixture:", res.Workspace)
			}
			if e == nil && res.Diff != "" {
				_, e = fmt.Fprint(out, res.Diff)
			}
		}
		if e = errors.Join(runErr, e); e != nil {
			return exitError{1, e}
		}
		return nil
	}}
	run.Flags().BoolVar(&dry, "dry-run", false, "show the workflow without running tools or creating files")
	run.Flags().BoolVar(&jsonOut, "json", false, "write a machine-readable result to stdout")
	c.AddCommand(run, workerDemoCommand(out))
	return c
}
func runConfig(path string) (config.Config, error) {
	if path != "" {
		return config.Load(path)
	}
	c, e := config.Load(projectConfig)
	if errors.Is(e, os.ErrNotExist) {
		return config.Parse(config.DefaultBytes())
	}
	return c, e
}
