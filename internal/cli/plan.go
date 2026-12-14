package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/Ali-Nasir-01/Heimdall/internal/planner"
	"github.com/Ali-Nasir-01/Heimdall/internal/workflow"
	"github.com/spf13/cobra"
)

func planCommand(out io.Writer) *cobra.Command {
	var model string
	var port int
	var timeout time.Duration
	var stdin, jsonOut bool
	cmd := &cobra.Command{
		Use:   "plan TASK",
		Short: "Generate a read-only plan with a trusted local Ollama server",
		Long:  "Generate a read-only plan with Ollama on 127.0.0.1. Use a trusted server started with cloud features disabled. Only TASK and context explicitly passed on stdin are sent.",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			p, err := planner.NewOllama(model, port, timeout)
			if err != nil {
				return err
			}
			var text string
			if stdin {
				data, err := io.ReadAll(io.LimitReader(cmd.InOrStdin(), planner.MaxContextBytes+1))
				if err != nil {
					return fmt.Errorf("read selected context: %w", err)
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
	cmd.Flags().StringVar(&model, "local-model", "", "installed Ollama model to use")
	cmd.Flags().IntVar(&port, "port", 11434, "local Ollama port on 127.0.0.1")
	cmd.Flags().DurationVar(&timeout, "timeout", 2*time.Minute, "maximum duration of the Ollama request")
	cmd.Flags().BoolVar(&stdin, "context-stdin", false, "include explicit UTF-8 text from stdin (up to 8 KiB)")
	cmd.Flags().BoolVar(&jsonOut, "json", false, "write a machine-readable plan")
	return cmd
}
