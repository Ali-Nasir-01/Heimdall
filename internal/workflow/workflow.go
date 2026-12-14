// Package workflow defines the boundaries between planning, coding, verification and review.
package workflow

import (
	"context"
	"errors"
	"fmt"
	"time"
)

type State string

const (
	Pending          State = "pending"
	Planning         State = "planning"
	Implementing     State = "implementing"
	Verifying        State = "verifying"
	Reviewing        State = "reviewing"
	ChangesRequested State = "changes_requested"
	Completed        State = "completed"
	Failed           State = "failed"
	Cancelled        State = "cancelled"
)

type Task struct {
	Description string `json:"description"`
}
type Plan struct {
	Summary    string   `json:"summary"`
	Acceptance []string `json:"acceptance"`
}
type Decision struct {
	Outcome  string
	Feedback string
}

const Approve = "approved"
const RequestChanges = "changes_requested"

type Planner interface {
	Plan(context.Context, Task) (Plan, error)
}
type Implementer interface {
	Implement(context.Context, Plan, string, string) error
}
type Verifier interface {
	Verify(context.Context, string) error
}

// ReviewInput contains the current handoff, not the working directory or prior
// conversation. VerificationPassed is set by the runner, never by a model.
type ReviewInput struct {
	Plan               Plan
	Patch              string
	VerificationPassed bool
}
type Reviewer interface {
	Review(context.Context, ReviewInput) (Decision, error)
}
type Workspace interface {
	Create(context.Context) (string, error)
	Diff(context.Context, string) (string, error)
}

type Result struct {
	Demo                bool    `json:"demo"`
	State               State   `json:"state"`
	History             []State `json:"history"`
	Plan                Plan    `json:"plan"`
	Workspace           string  `json:"workspace,omitempty"`
	Diff                string  `json:"diff,omitempty"`
	ReviewRetries       int     `json:"review_retries"`
	VerificationRetries int     `json:"verification_retries"`
	Error               string  `json:"error,omitempty"`
}
type Engine struct {
	Planner                                  Planner
	Implementer                              Implementer
	Verifier                                 Verifier
	Reviewer                                 Reviewer
	Workspace                                Workspace
	Timeout                                  time.Duration
	MaxReviewRetries, MaxVerificationRetries int
	OnState                                  func(State)
}

func (e Engine) Run(parent context.Context, t Task) (r Result, runErr error) {
	ctx, cancel := context.WithTimeout(parent, e.Timeout)
	defer cancel()
	move := func(s State) {
		r.State = s
		r.History = append(r.History, s)
		if e.OnState != nil {
			e.OnState(s)
		}
	}
	fail := func(step string, err error) error { return fmt.Errorf("%s: %w", step, err) }
	defer func() {
		if runErr == nil {
			return
		}
		if ctx.Err() != nil {
			runErr = errors.Join(ctx.Err(), runErr)
		}
		if errors.Is(runErr, context.Canceled) || errors.Is(runErr, context.DeadlineExceeded) {
			move(Cancelled)
		} else {
			move(Failed)
		}
		r.Error = runErr.Error()
	}()
	move(Pending)
	if err := ctx.Err(); err != nil {
		return r, err
	}
	move(Planning)
	var err error
	if r.Plan, err = e.Planner.Plan(ctx, t); err != nil {
		return r, fail("planning", err)
	}
	if err = ctx.Err(); err != nil {
		return r, err
	}
	if r.Workspace, err = e.Workspace.Create(ctx); err != nil {
		return r, fail("create workspace", err)
	}
	feedback := ""
	for {
		if err = ctx.Err(); err != nil {
			return r, err
		}
		move(Implementing)
		if err = e.Implementer.Implement(ctx, r.Plan, r.Workspace, feedback); err != nil {
			return r, fail("implementation", err)
		}
		if r.Diff, err = e.Workspace.Diff(ctx, r.Workspace); err != nil {
			return r, fail("collect diff", err)
		}
		move(Verifying)
		if err = e.Verifier.Verify(ctx, r.Workspace); err != nil {
			if ctx.Err() != nil || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
				return r, fail("verification", err)
			}
			if r.VerificationRetries >= e.MaxVerificationRetries {
				return r, fail("verification retries exhausted", err)
			}
			r.VerificationRetries++
			feedback = err.Error()
			continue
		}
		if err = ctx.Err(); err != nil {
			return r, err
		}
		const maxReviewPatchBytes = 128 << 10
		if len(r.Diff) > maxReviewPatchBytes {
			return r, fmt.Errorf("review patch exceeds %d bytes", maxReviewPatchBytes)
		}
		move(Reviewing)
		decision, err := e.Reviewer.Review(ctx, ReviewInput{Plan: r.Plan, Patch: r.Diff, VerificationPassed: true})
		if err != nil {
			return r, fail("review", err)
		}
		if err = ctx.Err(); err != nil {
			return r, err
		}
		switch decision.Outcome {
		case Approve:
			move(Completed)
			return r, nil
		case RequestChanges:
			if decision.Feedback == "" {
				return r, fmt.Errorf("review requested changes without feedback")
			}
			move(ChangesRequested)
			if r.ReviewRetries >= e.MaxReviewRetries {
				return r, fmt.Errorf("review retries exhausted: %s", decision.Feedback)
			}
			r.ReviewRetries++
			feedback = decision.Feedback
		default:
			return r, fmt.Errorf("invalid review decision %q", decision.Outcome)
		}
	}
}
