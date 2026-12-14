package workflow

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"
)

type fixture struct {
	planErr, implErr, workspaceErr, diffErr, verifyErr error
	verifyFails                                        int
	patch                                              string
	reviews                                            []ReviewInput
	decisions                                          []Decision
	feedback                                           []string
	block                                              bool
	cancel                                             context.CancelFunc
}

func (f *fixture) Plan(ctx context.Context, _ Task) (Plan, error) {
	if f.cancel != nil {
		f.cancel()
	}
	if f.block {
		<-ctx.Done()
		return Plan{}, ctx.Err()
	}
	return Plan{Summary: "plan"}, f.planErr
}
func (f *fixture) Implement(_ context.Context, _ Plan, _ string, feedback string) error {
	f.feedback = append(f.feedback, feedback)
	return f.implErr
}
func (f *fixture) Verify(context.Context, string) error {
	if f.verifyFails > 0 {
		f.verifyFails--
		return f.verifyErr
	}
	return nil
}
func (f *fixture) Review(_ context.Context, input ReviewInput) (Decision, error) {
	f.reviews = append(f.reviews, input)
	if len(f.decisions) == 0 {
		return Decision{Outcome: Approve}, nil
	}
	d := f.decisions[0]
	f.decisions = f.decisions[1:]
	return d, nil
}
func (f *fixture) Create(context.Context) (string, error) { return "workspace", f.workspaceErr }
func (f *fixture) Diff(context.Context, string) (string, error) {
	if f.patch != "" {
		return f.patch, f.diffErr
	}
	return "patch", f.diffErr
}
func engine(f *fixture) Engine {
	return Engine{Planner: f, Implementer: f, Verifier: f, Reviewer: f, Workspace: f, Timeout: time.Second, MaxReviewRetries: 1, MaxVerificationRetries: 1}
}

func TestEngine(t *testing.T) {
	broken := errors.New("broken")
	rejection := Decision{Outcome: RequestChanges, Feedback: "fix review finding"}
	tests := []struct {
		name     string
		f        fixture
		state    State
		err      string
		feedback []string
	}{
		{"happy", fixture{}, Completed, "", []string{""}},
		{"planning fails", fixture{planErr: broken}, Failed, "planning", nil},
		{"workspace fails", fixture{workspaceErr: broken}, Failed, "workspace", nil},
		{"implementation fails", fixture{implErr: broken}, Failed, "implementation", []string{""}},
		{"diff fails", fixture{diffErr: broken}, Failed, "collect diff", []string{""}},
		{"verify retry", fixture{verifyErr: broken, verifyFails: 1}, Completed, "", []string{"", "broken"}},
		{"verify exhausted", fixture{verifyErr: broken, verifyFails: 3}, Failed, "verification retries exhausted", []string{"", "broken"}},
		{"review retry", fixture{decisions: []Decision{rejection}}, Completed, "", []string{"", "fix review finding"}},
		{"review exhausted", fixture{decisions: []Decision{rejection, rejection}}, Failed, "review retries exhausted", []string{"", "fix review finding"}},
		{"review invalid", fixture{decisions: []Decision{{Outcome: "maybe"}}}, Failed, "invalid review", []string{""}},
		{"review missing feedback", fixture{decisions: []Decision{{Outcome: RequestChanges}}}, Failed, "without feedback", []string{""}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var events []State
			e := engine(&tt.f)
			e.OnState = func(s State) { events = append(events, s) }
			r, err := e.Run(context.Background(), Task{Description: "test"})
			if (err != nil) != (tt.err != "") || err != nil && !strings.Contains(err.Error(), tt.err) {
				t.Fatalf("err = %v; want %q", err, tt.err)
			}
			if r.State != tt.state || !reflect.DeepEqual(events, r.History) || !reflect.DeepEqual(tt.f.feedback, tt.feedback) {
				t.Fatalf("result = %+v; feedback = %v", r, tt.f.feedback)
			}
		})
	}
}
func TestDeadlineAndCancellation(t *testing.T) {
	t.Run("deadline", func(t *testing.T) {
		f := &fixture{block: true}
		e := engine(f)
		e.Timeout = 10 * time.Millisecond
		r, err := e.Run(context.Background(), Task{})
		if r.State != Cancelled || !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("state = %s; err = %v", r.State, err)
		}
	})
	t.Run("cancel between steps", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		e := engine(&fixture{cancel: cancel})
		r, err := e.Run(ctx, Task{})
		if r.State != Cancelled || r.Workspace != "" || !errors.Is(err, context.Canceled) {
			t.Fatalf("result = %+v; err = %v", r, err)
		}
	})
}

func TestReviewHandoff(t *testing.T) {
	for _, tc := range []struct {
		name, patch        string
		verifyFails, calls int
		state              State
	}{
		{"passing", "actual Git diff", 0, 1, Completed},
		{"verification fails", "diff", 5, 0, Failed},
		{"oversized patch", strings.Repeat("x", (128<<10)+1), 0, 0, Failed},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := &fixture{patch: tc.patch, verifyFails: tc.verifyFails, verifyErr: errors.New("tests failed")}
			r, _ := engine(f).Run(context.Background(), Task{Description: "test"})
			if r.State != tc.state || len(f.reviews) != tc.calls {
				t.Fatalf("state = %s, review calls = %d", r.State, len(f.reviews))
			}
			if tc.calls > 0 && (f.reviews[0].Patch != tc.patch || !f.reviews[0].VerificationPassed || f.reviews[0].Plan.Summary != "plan") {
				t.Fatal("review did not receive the verified patch and plan")
			}
		})
	}
}
