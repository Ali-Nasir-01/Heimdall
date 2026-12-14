# Heimdall implementation roadmap

[Design](design.md) · [Current status](status.md) · [Benchmark plan](benchmarks.md)

## The first workflow worth shipping

Stay in the signed-in Codex session you already use. Codex turns your request into an implementation brief. Heimdall delegates the coding work to DeepSeek, verifies the resulting patch independently, and returns that patch and the test results to Codex for review. If tests fail or review asks for changes, Heimdall repeats only the necessary step within a fixed retry limit. You see the result and decide what to merge.

Heimdall runs on the developer's machine; the AI can run through a supported subscription, a provider API, or a local runtime. You do not need a local model. Codex planning and review with a DeepSeek worker is the first reference workflow, not a hardcoded policy. Reverse the roles or use the same backend throughout when supported.

## Keep the existing structure

| Responsibility | Current home | Next change |
| --- | --- | --- |
| Commands and configuration | `internal/cli`, `internal/config` | Validate backend capabilities and show what will run or be sent before starting. |
| Orchestration and roles | `internal/workflow`, `internal/routing` | Keep one sequential state machine and one source of truth for retries, permissions, and verification gates. |
| Standalone model adapters | `internal/planner` on the planner review branches | Share typed, bounded results; keep provider calls separate from subprocesses and credentials. |
| Worktree and verification | `internal/local` | Use a detached worktree for the candidate change and separately enforce process, filesystem, and network restrictions. |
| Coding-worker runtime | Add `internal/worker` when the first worker exists | Produce a candidate patch from a bounded brief; do not grant unrestricted terminal access. |
| Desktop interface | Add `internal/mcp` for the first callable tool | Use a local stdio MCP server over the same workflow, not a second orchestrator. |

Do not add empty packages just to match a diagram. Keep persistent storage, dashboards, concurrent workers, Kubernetes, and automatic routing out of this milestone.

## Reviewable sequence

1. **Finish the planning adapters.** Confirm what merged, keep the mock workflow deterministic, and test local Ollama and the DeepSeek API contract without real credentials. Plan actions are separate from live edits. A paid or quota-consuming smoke test uses one synthetic task only after explicit approval. Standalone Codex subprocess planning stays disabled if the required permission boundary cannot be verified.
2. **Prove a DeepSeek worker on a synthetic repo.** Start with explicit file excerpts and a bounded candidate patch. The engine applies it only to an isolated worktree after validating the allowed paths, then runs trusted tests in a separately restricted environment. Use fake responses to show that malformed patches, out-of-scope edits, failed tests, and cancellation cannot yield approval or contaminate the caller's checkout. A worktree is not a sandbox. Do not let the worker add tools, access credentials, recur into Heimdall, or push/merge.
3. **Connect the user's existing Codex Desktop session.** Once the bounded tool contract works offline, expose a small local stdio MCP surface: delegate a task, read its status/result, and retrieve the verified patch. Derive the repository scope and model-send permission from user-approved run configuration, never from a model-generated tool argument. Codex remains signed in through its own client and reviews from that session; Heimdall does not need a separate Codex login or editing permissions for this path. Send the acceptance checks, actual patch, and verifier results rather than the worker transcript. Start with zero or one correction, then increase only with tests.
4. **Benchmark before claiming savings.** Compare Codex-only, DeepSeek-only, and both mixed role allocations against the same fresh Go tasks and acceptance checks. Publish task success, premium usage where observable, API cost per successful task, elapsed time, and retries. Record missing metrics as unavailable; distinguish subscription allowance from API charges. Expand to new agents or parallel work only after the reference flow is useful and repeatable.

## MVP acceptance

From the signed-in Codex Desktop session, submit a routine task against a synthetic Go fixture. With separate authorization for the provider request, one DeepSeek worker completes a patch, Heimdall independently runs the configured checks, and Codex receives a compact result and reviews the actual diff without manual copy-paste. A failed verifier, denied provider send, or timeout cannot be treated as success. The original checkout and `main` stay untouched.

## Integration references

- [Codex support for local stdio MCP servers](https://learn.chatgpt.com/docs/extend/mcp?surface=cli)
- [DeepSeek's documented Codex integration](https://api-docs.deepseek.com/quick_start/agent_integrations/codex/): an option for a later isolated coding-worker runtime. Do not use the automatic setup to modify the user's default Codex configuration; never copy its subscription credentials.
