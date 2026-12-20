package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/Ali-Nasir-01/Heimdall/internal/planner"
	"github.com/Ali-Nasir-01/Heimdall/internal/workflow"
	"github.com/spf13/cobra"
)

type contextPlanner interface {
	PlanWithContext(context.Context, workflow.Task, string) (workflow.Plan, error)
}

type planOptions struct {
	backend    string
	model      string
	port       int
	timeout    time.Duration
	allowCloud bool
}

func (o planOptions) selectPlanner(cmd *cobra.Command) (contextPlanner, error) {
	switch o.backend {
	case "ollama":
		if o.allowCloud {
			return nil, errors.New("--allow-cloud requires a cloud backend")
		}
		return planner.NewOllama(o.model, o.port, o.timeout)
	case "deepseek":
		if !o.allowCloud {
			return nil, errors.New("sending the task and selected context to DeepSeek requires --allow-cloud on this invocation")
		}
		if cmd.Flags().Changed("port") || cmd.Flags().Changed("local-model") {
			return nil, errors.New("--port and --local-model apply only to Ollama")
		}
		return planner.NewDeepSeek(o.timeout)
	case "codex":
		return nil, errors.New("Codex subscription planning is unavailable because Heimdall cannot disable all editing tools through documented CLI settings")
	default:
		return nil, errors.New("unknown planning backend (choose ollama or deepseek)")
	}
}

func planCommand(out io.Writer) *cobra.Command {
	var opts planOptions
	var stdin, jsonOut bool
	cmd := &cobra.Command{
		Use:   "plan TASK",
		Short: "Generate a read-only plan with Ollama or DeepSeek",
		Long: `Heimdall runs on your machine. A local model is optional.
Ollama uses a trusted server on 127.0.0.1 with cloud features disabled.
DeepSeek uses your DEEPSEEK_API_KEY and requires --allow-cloud each time.
API usage may incur charges.
Only TASK and optional --context-stdin text are included as planning input.
Codex subscription planning is pending documented editing-tool controls.`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			p, err := opts.selectPlanner(cmd)
			if err != nil {
				return err
			}
			var text string
			if stdin {
				data, err := io.ReadAll(io.LimitReader(cmd.InOrStdin(), planner.MaxContextBytes+1))
				if err != nil {
					return errors.New("could not read selected context")
				}
				if len(data) > planner.MaxContextBytes {
					return errors.New("selected context exceeds 8 KiB")
				}
				text = string(data)
			}
			res, err := p.PlanWithContext(cmd.Context(), workflow.Task{Description: args[0]}, text)
			if err != nil {
				return exitError{1, err}
			}
			if jsonOut {
				return json.NewEncoder(out).Encode(res)
			}
			if _, err = fmt.Fprintln(out, res.Summary); err != nil {
				return err
			}
			for _, check := range res.Acceptance {
				if _, err = fmt.Fprintf(out, "- %s\n", check); err != nil {
					return err
				}
			}
			return nil
		},
	}
	cmd.SetFlagErrorFunc(func(*cobra.Command, error) error {
		// Flag parser diagnostics can include user-supplied values.
		return errors.New("invalid plan flags (see heimdall plan --help)")
	})
	cmd.Flags().StringVar(&opts.backend, "backend", "ollama", "planner to use (ollama or deepseek)")
	cmd.Flags().BoolVar(&opts.allowCloud, "allow-cloud", false, "send the task and selected context to the chosen cloud provider for this plan")
	cmd.Flags().StringVar(&opts.model, "local-model", "", "installed Ollama model to use")
	cmd.Flags().IntVar(&opts.port, "port", 11434, "local Ollama port on 127.0.0.1")
	cmd.Flags().DurationVar(&opts.timeout, "timeout", 2*time.Minute, "maximum provider request duration (up to 10m)")
	cmd.Flags().BoolVar(&stdin, "context-stdin", false, "include explicit UTF-8 text from stdin (up to 8 KiB)")
	cmd.Flags().BoolVar(&jsonOut, "json", false, "write a machine-readable plan")
	return cmd
}
