# Benchmarking token use and cost

[README](../README.md#can-orchestration-save-premium-model-tokens) · [Design](design.md)

**Status: no live Heimdall benchmark results yet.** The offline demo validates the orchestration loop, not model quality, token savings, subscription limits, or pricing.

## What external experiments found

| Source | What was measured | What it means for Heimdall |
| --- | --- | --- |
| [Saad, Rahman, and Sharma, 2026 preprint](https://arxiv.org/html/2612.02273v1), Table V and Figure 5 | On 100 SWE-bench Pro issues per configuration, cheaper read-only delegates lowered median execution cost by 13.0%–13.6% across two lead models. Median cumulative input tokens at the lead also fell; the analysis attributed this to fewer steps, not consistently smaller prompts. Some individual issues cost more with delegation. | Direct evidence that delegation can reduce usage at the more expensive model in a tested setup. The reported percentages are dollar-cost reductions, not token reductions. The delegates were read-only, unlike a worker that implements patches. |
| [Aider architect/editor benchmark](https://aider.chat/2024/09/26/architect.html#full-results), 2024 | In Aider's diff-editing configuration, an o1-preview architect with a DeepSeek editor passed 80.5%, versus 79.7% for o1-preview alone. These are pass rates, not token counts or costs. | A historical example of splitting planning and editing without an observed drop on that benchmark. It does not establish anything about current model versions or Heimdall's savings. |

## Planned comparison

1. Compare four configurations on the same versioned tasks and starting commits: **premium-only**, **lower-cost-only**, **premium planner + lower-cost worker**, and **lower-cost planner + premium worker**. Keep the reviewer fixed across the two mixed configurations so the comparison isolates the planner/worker swap. Where a model is reused, keep its version fixed across runs. Use the same acceptance tests and comparable limits. Include fixes and small features, not just a happy-path demo.
2. Repeat and interleave runs. Record model/provider and harness versions, settings, timeout and retry counts, test outcomes, and elapsed time. Grade with fixed tests and a predeclared rubric for any requirements tests cannot cover.
3. Report task pass rate beside **premium input and output tokens** per attempted task and per passed task. Report cached input separately when available without counting it twice; show reasoning/output accounting as exposed by the provider. Compare the same premium model's counters across configurations. Report all backends' usage separately because tokenizers and accounting can differ.
4. Report billed API cost per attempted and per passed task including failed attempts and retries. Keep subscription usage and local compute separate; do not turn subscription usage into an estimated API bill or infer remaining quota from token counts. If a backend does not expose a count, mark it unavailable, not zero.
5. Publish summaries with run counts and uncertainty. Treat a mixed workflow as a win only if it saves premium use while meeting the quality bar. A smaller bill or fewer premium tokens alone is not evidence of equal quality or fewer tokens overall.

The question is whether either allocation saves premium usage without hurting task success. Keep handoffs comparable across configurations: the reviewer gets the patch and test results, not the full prior conversation. Extra review rounds, retries, and repeated context can offset savings, so record them.
