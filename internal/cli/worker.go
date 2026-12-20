package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"time"

	"github.com/Ali-Nasir-01/Heimdall/internal/worker"
	"github.com/spf13/cobra"
)

func workerDemoCommand(out io.Writer) *cobra.Command {
	var files []string
	var verifier string
	var jsonOut bool
	cmd := &cobra.Command{
		Use:   "worker-demo TASK",
		Short: "Try an offline coding handoff on a disposable Go fixture",
		Long: `Send TASK and selected fixture files to a deterministic fake worker.
The worker always proposes the same greeting. Heimdall validates the change,
shows the candidate Git diff and reports a separate fixture test result.`,
		Example: `  heimdall worker-demo "Implement Hello" --file greeting.go --file greeting_test.go --json`,
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx, cancel := context.WithTimeout(cmd.Context(), 2*time.Minute)
			defer cancel()
			result, err := worker.Demo(ctx, args[0], files, verifier)
			if result.CandidateDiff != "" {
				var outputErr error
				if jsonOut {
					outputErr = json.NewEncoder(out).Encode(result)
				} else {
					_, outputErr = fmt.Fprintf(out, "Candidate Git diff\n%s\nFixture verification (%s, go test): %s\n", result.CandidateDiff, result.Verifier, result.Verification)
				}
				if outputErr != nil {
					return outputErr
				}
			}
			if err != nil {
				return exitError{1, err}
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&verifier, "verifier", "host", "choose host or docker (requires a local Linux engine and the pinned cached Go image)")
	cmd.Flags().StringArrayVar(&files, "file", nil, "select greeting.go (required) and optionally greeting_test.go (read-only), up to 4 KiB each")
	cmd.Flags().BoolVar(&jsonOut, "json", false, "write the candidate diff and verification result as JSON")
	return cmd
}
