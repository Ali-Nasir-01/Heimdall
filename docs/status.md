# Heimdall project status

**2026-12-14: Milestones 0 and 1 implemented.** Heimdall 0.1.0 is an offline CLI demo, not a live coding orchestrator. The MVP is on a GitHub review branch.

- Foundation: Go module, Cobra CLI, strict versioned config, structured progress logs, tests and Linux/macOS CI definition.
- [Offline worker demo](../README.md#try-the-offline-coding-worker) accepts an explicit fixture selection, validates one replacement, and reports a detached candidate diff and independent Go test result. The provider is a deterministic fake. General provider patches require a restricted runtime.
- [Restricted verification](../SECURITY.md#restricted-fixture-verification) is opt-in for the trusted worker fixture. The default host path works without Docker. Live provider code remains outside this prototype.
- Offline MVP: deterministic planner, implementer and reviewer; real Git patch and Go verification; bounded review/verification retries and cancellation; no-side-effect dry run.
- Known limitations: a single greeting exercise, temporary fixtures stay for inspection, no general command execution or live implementation/review.
- Milestone 2 started: `workspace create` and `workspace diff` create and inspect detached Git worktrees. See `docs/decisions/0002-detached-workspaces.md`.
- Offline backend routing: independently select planner, implementer, and reviewer. Only deterministic mocks are registered, and the read-only mock cannot implement.
- Standalone planning supports Ollama (default) and DeepSeek (`--backend deepseek --allow-cloud`). Both use only explicit input and validate a read-only plan. Tests use fake providers. The full `run` workflow remains mock-only.
- [Codex subscription planning](../README.md#subscription-access) is blocked pending documented controls for disabling built-in editing tools.
- Next: verify a standalone plan with an installed local model before wiring it into the full workflow. Keep live edits gated on runtime permissions and independent verification.
- The project is named Heimdall. The Go module and local Git remote point to `github.com/Ali-Nasir-01/Heimdall`.
