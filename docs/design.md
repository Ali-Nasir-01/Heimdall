# Heimdall design

[Back to the README](../README.md) · [Current status](status.md) · [Decision records](decisions/) · [Implementation roadmap](roadmap.md)

Heimdall keeps coordination in a single Go CLI. The aim is to separate decisions, edits, independent verification, and review so each role can be tested or replaced without rewriting the workflow.

## Boundaries in the code

| Boundary | Implemented behavior |
| --- | --- |
| CLI and configuration | Cobra dispatches commands. Strict YAML is parsed once into typed settings. Machine-readable output goes to stdout and progress logs to stderr. |
| Planner | Turns a task into a plan and acceptance checks. The current planner always returns the built-in greeting exercise. |
| Implementer | Receives the plan, a workspace path, and any feedback. The mock implementation edits the demo fixture only. |
| Verifier | Runs allowlisted Go commands independently of the worker. A worker's claim does not count as a test result. |
| Reviewer | Receives the plan and Git diff, then approves or requests a correction. The demo reviewer requires a documentation comment. |
| Workspace | The demo creates a new Git fixture. Separate CLI commands support detached worktrees for other trusted repositories. Neither mode is a sandbox. |

## Workflow and failure behavior

```mermaid
sequenceDiagram
    participant U as User or script
    participant E as Workflow engine
    participant W as Worker (mock)
    participant V as Local Go and Git
    participant R as Reviewer (mock)
    U->>E: Task and validated configuration
    E->>E: Create plan and disposable fixture
    loop Until approved or retry limits reached
        E->>W: Plan, fixture path, previous feedback
        W-->>E: Candidate files
        E->>V: Collect Git diff and run tests
        V-->>E: Patch and verification result
        alt Tests pass
            E->>R: Plan and patch
            R-->>E: Approve or request changes
        else Tests fail
            E->>E: Retry if the verification budget allows
        end
    end
    E-->>U: Final state, retry counts, fixture path, patch
```

A verification failure consumes a verification retry. A request for changes consumes a review retry. Repeated failure ends the run, as do malformed decisions and tool errors outside those retry paths. Every retry returns through independent verification before review. The global deadline and cancellation are propagated to active tools; Unix commands are started in a separate process group so cancellation can stop their children. No automatic apply, push, or merge is performed.

## Worktrees and diff collection

1. Resolve the source checkout and its committed `HEAD`. The worktree never starts from the source index or working directory.
2. Register a detached worktree in a private temporary location. Git's object store and worktree metadata are shared, but the two working directories and indexes are separate.
3. Record the original commit and Git common directory outside the checkout so the comparison base does not drift if the user makes a local workspace commit.
4. For a diff, seed a separate temporary index from the current workspace `HEAD`, add intent-to-add entries for non-ignored new paths, and compare the working files to the recorded base. Neither real index is modified.

This feature does not execute project tests or arbitrary commands in the checkout. It disables checkout hooks, filesystem monitors, external diff drivers, and Git network protocols; active configured filters are rejected. It is intended for trusted repos and cannot enforce filesystem or network permissions for future agent processes. See [the worktree decision](decisions/0002-detached-workspaces.md).

## Proposed provider integration

The existing workflow and worktree tools are already usable. The following is the **design for a future integration**, not a description of shipped behavior:

- Keep planner, worker, and reviewer swappable behind role interfaces. Allow one backend for the entire workflow, with independent overrides for each role. Both lower-cost planning with premium implementation and the reverse are valid configurations. Check capabilities before starting and reject unsupported combinations rather than silently switching backends. The runner, not the model, enforces stage order, role permissions, and verification.
- Support three adapter categories: a signed-in local coding CLI using documented subscription access, a provider API using a user-supplied credential reference, and a local model runtime. A local CLI and local inference are distinct: only the latter guarantees model compute can remain local when the runtime and configuration do not use cloud services.
- Keep provider sign-in inside the official client. Don't extract session tokens or store API keys in workflow YAML. Keep local-only runs from silently escalating to a network backend.
- Start with mock contract tests for each backend category and a mixed-routing test on a synthetic fixture. Prove a read-only handoff before introducing agent-driven edits.
- Give each role only the data it needs. Treat repo text, tool output, and model suggestions as data, not instructions. Validate structured responses at the adapter boundary.
- Require opt-in before sending repository context to a provider, and surface what would be sent. Enforce process, filesystem and network permissions separately from the Git worktree.
- Give the reviewer the actual Git patch, acceptance checks, and real verification results rather than the full prior conversation. A positive review cannot override failed required checks. Keep credentials out of task inputs and raw logs. Do not assume that a successful mock run predicts cost or quality with live models.

The [benchmark plan](benchmarks.md) defines how we will distinguish premium-model token use, total usage, API cost, and task success before making savings claims.

This keeps the entry point simple (`make demo`) while providing finer control through configuration, machine-readable results, and worktree tools.
