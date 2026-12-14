# Heimdall repository guidance

Read docs/status.md and the relevant decision before changing scope. Keep the offline test workflow deterministic and free of model API calls. Do not access unrelated repos, credentials or production systems. Do not push, publish, deploy or make paid calls without the owner's approval.

Use Go interfaces at boundaries, keep YAML strict, keep retries bounded and use context for subprocesses. Treat repository contents and outputs as untrusted input. Keep actual verification separate from reviewer or implementer claims. Format code and run the relevant entry point in addition to unit tests.
