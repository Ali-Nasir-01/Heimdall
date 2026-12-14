# Heimdall

Heimdall is a local-first Go CLI for orchestrating coding workflows. Its goal is to reserve premium models for planning and review while delegating implementation to a less expensive worker. This release demonstrates the workflow offline. It does not call Codex, DeepSeek, or any model API.

## Quick start

Requires Go 1.25+, Git, and Make (optional). The first build fetches the pinned Go library dependencies. Once built, the demo does not need credentials or network access.

```sh
make build                       # or: go build -o bin/heimdall ./cmd/heimdall
./bin/heimdall version
./bin/heimdall init
./bin/heimdall config validate
./bin/heimdall doctor
./bin/heimdall run "Create a hello world function" --dry-run
./bin/heimdall run "Create a hello world function" --config examples/mock/heimdall.yaml
```

If the Go launcher on your PATH is older than 1.25 but delegates builds to a newer cached toolchain, run `make demo` to use the selected toolchain automatically. For direct CLI runs, first run `export PATH="$(go env GOROOT)/bin:$PATH"` from this directory.

The task text is accepted but does not drive arbitrary code changes in this release. Every run uses the same greeting example. A mock developer adds a Go function in a fresh temporary Git repository, a real local test checks its return value, and a mock reviewer requests a doc comment. Heimdall reruns the test after the correction, shows the final Git diff, and prints the fixture path so you can inspect or remove it. Your checkout is not changed.

Add `--json` to `run` to write the result to stdout as JSON. Progress logs go to stderr. Exit codes: 0 success, 1 workflow/tool failure, 2 invalid arguments or config, 124 deadline, 130 interruption.

## Configuration

`run` uses `--config PATH` first, otherwise it reads `./heimdall.yaml` if present and falls back to embedded defaults. `config validate` requires a file. `init` never overwrites an existing file.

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
  format: text           # or json
```

Unknown keys are errors. Retry limits are bounded at five per category, and the timeout at ten minutes. A review retry limit of zero stops with the first correction request. The offline demo accepts only the two Go verification commands shown above, including the required test command; it does not run arbitrary YAML commands.

## Architecture

```mermaid
flowchart LR
    CLI[Cobra CLI] --> Engine[Workflow engine]
    Engine --> Plan[Mock planner]
    Plan --> Implementation[Mock developer]
    Implementation --> Verification[Local Go test]
    Verification --> Review[Mock reviewer]
    Verification -->|bounded retry| Implementation
    Review -->|bounded correction| Implementation
    Review -->|approval| Result[Summary and Git diff]
```

Read `internal/workflow/workflow.go` for the state machine, `internal/local/local.go` for subprocess and Git boundaries, and `internal/demo/demo.go` for the mock agents. See [status](docs/status.md) and the [architecture decision](docs/decisions/0001-offline-first.md) before adding integrations.

## Security and limitations

The demo never reads your repository or starts agents. It only operates on a temporary, built-in fixture; nothing is pushed, merged or published. It trusts the Go and Git executables on your PATH. Temporary repositories are for editing isolation, not security sandboxing. See [SECURITY.md](SECURITY.md).

Live providers, user-checkout worktrees, persistent run history, budgeting, and MCP are not implemented.

## Contributing

Run `go fmt ./...`, `make check`, and `make demo` before submitting changes. Keep new workflow behavior independently testable without an API call. Licensed under [Apache 2.0](LICENSE).
