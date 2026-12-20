# Security

The offline workflow runs a fixed, built-in Go exercise. Separate workspace commands create and inspect detached Git checkouts in repositories you trust; they do not run project code. The demo does not connect to providers, inspect your checkout, read API credentials, or accept arbitrary commands. Build dependencies are locked by go.sum. Runtime subprocesses use an explicit environment allowlist, no shell, bounded output and a workflow deadline. On Unix, cancellation kills the subprocess group. A trusted Go and Git on PATH are required.

The standalone `plan` command defaults to a trusted Ollama daemon on IPv4 loopback. Selecting DeepSeek requires `--allow-cloud` each time. Heimdall sends the task and optional selected stdin as model input, and uses `DEEPSEEK_API_KEY` in the HTTPS authorization header. Keep other secrets out of the task and selected context. Treat generated plans as untrusted suggestions. [Planner controls and limits](README.md#generate-a-read-only-plan)

A temporary Git repository is not a sandbox. Do not extend the demo to run untrusted code or agent-provided commands without a separate, enforced execution boundary. Treat repository content and provider responses as data. Do not pass unrelated environment variables or automatically send repository contents off-machine.

For private development, report suspected issues to the project owner privately. No public disclosure channel exists yet.

## Restricted fixture verification

`worker-demo --verifier docker` is an opt-in prototype for the fixed greeting exercise. It trusts the local user, temporary directory, Git executable, pinned image, Docker daemon and Linux kernel. On macOS it also trusts OrbStack and its file sharing. The client uses Docker Engine API v1.45 on `/var/run/docker.sock` (Linux) or `~/.orbstack/run/docker.sock` (macOS). Access to this socket is powerful. The client uses a direct Unix connection and ignores Docker contexts, proxy settings and registry credentials.

Heimdall builds a private snapshot from the validated greeting template, its fixed test and a runtime settings test. The only host bind is that directory, read-only. The container receives no checkout, Git metadata, Docker socket, user command or forwarded host environment. The pinned Go entrypoint runs the three named files. The job uses UID and GID 65534, a read-only root, no network beyond loopback, no IPC namespace sharing, dropped capabilities, no new privileges and built-in seccomp. It has one CPU, 768 MiB of memory, zero swap, 96 processes and a 384 MiB executable tmpfs for Go's build cache and test binary.

Before startup the client checks daemon capabilities and the recorded job configuration. The fixture checks identity, read-only mounts, process restrictions, network devices, socket absence and cgroup limits from inside the running container. Success requires a zero exit status. Container logs are disabled. The client bounds JSON responses at 128 KiB, allows 90 seconds for verification (including compilation), sets a 20-second Go test timeout and allows five seconds for forced removal even on cancellation. A cleanup failure fails verification. If the client or daemon terminates abruptly, a temporary container or snapshot can remain.

These checks exercise the runtime contract on trusted input. A worktree isolates file edits. Running arbitrary provider code still requires separate security review and stronger isolation.
