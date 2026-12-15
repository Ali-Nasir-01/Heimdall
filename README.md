# Heimdall

![Illustration of Heimdall watching over a softly illuminated bridge between snowy mountain peaks](docs/assets/heimdall-bifrost.jpg)

### The watchman at the bridge

In [Norse mythology](https://historiska.se/en/explore-history/history-hub/heimdall-forefather-of-humankind/), Heimdall keeps watch at Bifröst and sounds his horn when danger approaches. The project takes its name from that job: hand work between roles, and make it clear what passed the checks before it moves on.

## AI orchestration for coding workflows

**Heimdall is an AI coding orchestration CLI in Go, designed to let you choose what handles planning, implementation, and review.** Its offline demo shows how a multi-agent coding workflow hands a task from planning to implementation, runs real tests, and reviews the resulting Git diff. If review requests a correction, verification runs again.

The goal is provider-agnostic LLM orchestration: use the same backend for the whole workflow, or choose a different agent or model for each role.

[Quick start](#quick-start) · [Advanced usage](#advanced-usage) · [Project structure](#project-structure) · [Design details](docs/design.md)

> **Status:** The workflow uses deterministic mock agents. Tests and Git operations are real. The backend options below are planned, not available in the offline demo.

### Bring your own AI backend (planned)

| Option | How it would work |
| --- | --- |
| **Subscription via a local coding CLI** | Reuse a CLI you're already signed in to, where the provider officially supports it. The CLI runs on your computer but can still send requests to the provider. |
| **Your own API key** | Connect directly to a supported model API using your own credentials. API access and billing are separate from a CLI subscription. |
| **Local models** | Point Heimdall at a compatible model runtime on your machine. When all selected backends are local, the workflow should not need a cloud model request. |

Start with one backend for every role, or choose a backend separately for planning, implementation, and review. A lower-cost or local model can plan while a premium model implements, or a premium model can plan while a lower-cost model implements. Choose the reviewer independently. These are examples, not fixed presets: price doesn't determine permissions or eligibility, and Heimdall won't silently switch a local model to a cloud service.

### Can orchestration save premium-model tokens?

A [controlled software-engineering preprint](https://arxiv.org/html/2612.02273v1) found that assigning subtasks to cheaper read-only delegates reduced the lead model's input-token use and lowered median execution cost by **13.0%–13.6%** on SWE-bench Pro. The percentage is a **cost** result, not a token reduction. The study did not test Heimdall or the Codex–DeepSeek workflow.

Heimdall has not measured live token or cost savings yet. See the [benchmark plan](docs/benchmarks.md) for how we intend to test whether delegation saves premium-model usage without sacrificing task quality.

## Quick start

You'll need **Go 1.25+**, **Git**, and **Make**. From a checkout that contains this README:

```sh
make demo
```

No API key or model subscription is needed. The first build may download pinned Go dependencies. The demo itself runs offline and leaves your checkout alone.

```mermaid
flowchart LR
    P["1 · Plan"] --> I["2 · Implement"]
    I --> T["3 · Run real tests"]
    T --> V["4 · Review the Git diff"]
    T -->|bounded retry| I
    V -->|request a correction| I
    V -->|approve| R["5 · Show the patch"]
    classDef stage fill:#14263b,stroke:#49637d,color:#eef5ff
    classDef done fill:#153a39,stroke:#64b8a9,color:#e3fffa
    class P,I,T,V stage
    class R done
```

In the demo, the worker adds a Go greeting, the reviewer asks for a doc comment, and the tests run again before approval. The CLI prints the final patch and the temporary fixture path. The task text doesn't make the mock worker write arbitrary software.

### Try the offline coding worker

Heimdall runs on your machine. A local model is optional. The worker demo uses a deterministic fake provider and needs only the same Go and Git tools as the quick start.

```sh
make worker-demo
```

To get JSON from the built CLI, use the Go toolchain selected for this checkout.

```sh
PATH="$(go env GOROOT)/bin:$PATH" ./bin/heimdall worker-demo "Implement Hello" --file greeting.go --file greeting_test.go --json
```

The command creates a fresh synthetic repository. `--file` selects files inside that fixture. Select `greeting.go` for editing and optionally include `greeting_test.go` as read-only context. The task and each file have a 4 KiB limit. The fake worker always proposes the same greeting.

Heimdall accepts one JSON replacement of at most 12 KiB with exactly three fields, `path`, `before` and `after`. The original text must match the tracked file. Only the greeting literal can vary within a fixed Go template. Heimdall reconstructs the fixture from that text in a detached worktree and asks Git for the actual `candidate_diff`. The separate `verification` field reports the trusted fixture test result. Failed verification returns a nonzero exit code and keeps the diff in the output. Omit `--json` for a readable patch.

The demo discards its temporary repository and worktree after the run. The worktree isolates edits. Running arbitrary provider patches requires a separate, restricted execution environment.

#### Opt in to restricted fixture verification

The worker uses the host Go toolchain by default. To run its trusted test in a local Linux container, use the same input with `--verifier docker`.

```sh
./bin/heimdall worker-demo "Implement Hello" --file greeting.go --verifier docker --json
```

This requires a trusted Docker Engine on Linux or OrbStack on macOS, cgroup v2, built-in seccomp and this cached [official Go image](https://hub.docker.com/layers/library/golang/1.26-alpine/images/sha256-c8fe9eb001d3a0ae74c71fc47fa9c2e4b4fb455b6cffeb3623ff756549f237ec?tab=layers).

```text
golang@sha256:3082400e369fa24d5fc60bca20edab3f6d604e0c5a690ec66b295eff4dd87ade
```

Heimdall uses only the local cache. If the image, engine or required controls are unavailable, the command fails without retrying on the host. JSON includes the selected `verifier`, Git's `candidate_diff` and the independent `verification` outcome. The fixture includes a trusted test of the observed container settings. See [runtime requirements and trust assumptions](SECURITY.md#restricted-fixture-verification).

## Advanced usage

Build the executable and use the Go toolchain selected for this checkout:

```sh
make build
export PATH="$(go env GOROOT)/bin:$PATH"
./bin/heimdall doctor
./bin/heimdall init
./bin/heimdall config validate
./bin/heimdall run "Create a hello world function" --dry-run --json
./bin/heimdall run "Create a hello world function" --config examples/mock/heimdall.yaml --json
```

`init` creates `heimdall.yaml` without overwriting an existing file. `run` prefers `--config PATH`, then the current directory's `heimdall.yaml`, then built-in defaults. `--json` keeps the result on stdout and progress logs on stderr. A dry run does not start tools or create a fixture.

<details>
<summary><strong>Configure deadlines, retries, and verification</strong></summary>

```yaml
version: "1"
workflow:
  timeout: 2m
  max_review_retries: 1
  max_verification_retries: 1
verification:
  commands:
    - [go, test, ./...]
    - [go, vet, ./...]   # optional
logging:
  format: json
```

Optional role routing is available for **offline fixtures only**. Add this to the same configuration:

```yaml
backends:
  default: mock
  planner: mock-readonly
  reviewer: mock-readonly
```

The implementer inherits `mock`; the planner and reviewer use a backend that has no editing role. An unknown backend or an attempt to use `mock-readonly` for implementation fails before tools run. Use `run --dry-run --json` to inspect the resolved roles. Neither backend calls a real model.

Unknown keys are rejected. The two retry counters are independent (0–5 each); the workflow timeout is capped at ten minutes. The demo accepts only the listed Go commands, with `go test` required. It does not execute arbitrary commands from YAML.

</details>

### Work in a separate Git checkout

These commands are useful even without a model. Start from the committed `HEAD` of a repository you trust, make a change in the detached checkout, then inspect a patch:

```sh
./bin/heimdall workspace create . --json
# Make edits in the checkout path returned above, not in the original repo.
./bin/heimdall workspace diff "/path/returned/by/create/checkout"
```

Staged, unstaged, and untracked changes in the source checkout are not copied. The diff includes non-ignored new files and does not change either real Git index. Heimdall retains the checkout so you can inspect it; when finished, save any changes you want before using `git worktree remove` from the source repository. A worktree is editing isolation, **not a security sandbox**.

## Project structure

| Path | Responsibility |
| --- | --- |
| `cmd/heimdall/` | Entry point and signal handling |
| `internal/cli/` | Cobra commands, output formats, and exit codes |
| `internal/config/` | Versioned YAML, defaults, and validation |
| `internal/workflow/` | State machine, interfaces, retry limits, and cancellation |
| `internal/demo/` | Mock planner, worker, and reviewer |
| `internal/worker/` | Offline fixture handoff and candidate validation |
| `internal/routing/` | Backend selection and role capability checks |
| `internal/local/` | Go verification, subprocess boundaries, fixtures, and Git worktrees |
| `examples/mock/` | Copyable offline configuration |
| `docs/` | Design notes, decisions, and current milestone status |

Read the [design deep dive](docs/design.md) for data flow, worktree internals, trust boundaries, and how real providers could fit later. See [project status](docs/status.md) for what is implemented versus planned and [SECURITY.md](SECURITY.md) for deployment limits.

## Contributing

Run `go fmt ./...`, `make check`, and `make demo`. Use a feature branch and a [Conventional Commit](https://www.conventionalcommits.org/) such as `feat(workspace): describe the change`. Keep tests independent of paid APIs.

[Apache-2.0](LICENSE) · Hero artwork is an original generated illustration of the Norse myth.
