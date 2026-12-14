# 0001: Prove the workflow without providers

**Accepted for Milestones 0 and 1.**

Use a small Go modular monolith. Cobra owns CLI parsing, strict YAML is confined to the config package, and small Go interfaces keep subprocesses and mocks out of the engine. Drive the workflow sequentially with separate budgets for verification and review retries; every successful review follows independent local verification.

The demonstration uses a new temporary Git repository, not the caller's checkout. Git computes the actual patch and includes newly created files through the fixture's isolated index. The fixture is retained for inspection; tests clean up their own fixtures. No model or provider adapters are needed to prove the first loop.

The demo costs no model calls, but its deterministic output cannot validate model quality or savings. Implementing real providers requires explicit consent before repository content leaves the machine, separate runtime permissions, and a safe workspace policy.
