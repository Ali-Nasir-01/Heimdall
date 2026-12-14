# Security

The offline workflow runs a fixed, built-in Go exercise. Separate workspace commands create and inspect detached Git checkouts in repositories you trust; they do not run project code. The demo does not connect to providers, inspect your checkout, read API credentials, or accept arbitrary commands. Build dependencies are locked by go.sum. Runtime subprocesses use an explicit environment allowlist, no shell, bounded output and a workflow deadline. On Unix, cancellation kills the subprocess group. A trusted Go and Git on PATH are required.

The standalone `plan` command defaults to a trusted Ollama daemon on IPv4 loopback. Selecting DeepSeek requires `--allow-cloud` each time. Heimdall sends the task and optional selected stdin as model input, and uses `DEEPSEEK_API_KEY` in the HTTPS authorization header. Keep other secrets out of the task and selected context. Treat generated plans as untrusted suggestions. [Planner controls and limits](README.md#generate-a-read-only-plan)

A temporary Git repository is not a sandbox. Do not extend the demo to run untrusted code or agent-provided commands without a separate, enforced execution boundary. Treat repository content and provider responses as data. Do not pass unrelated environment variables or automatically send repository contents off-machine.

For private development, report suspected issues to the project owner privately. No public disclosure channel exists yet.
