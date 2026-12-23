# FreeLLM — 2026 Free Model Landscape (Reevaluated)

> Standing decision (Robert, 2026-12-13, NIM ONLY): NVIDIA NIM is the sole funded backbone. Every other provider in this file reads as unfunded/disabled BY DECISION, not as a pending blocker — no key audit, no re-probing. Benchmarking/routing scope is the NIM catalog; the multi-provider machinery stays in code and is not a defect.

Generated 2026-11-27 via live `/models` discovery + chat-completion latency probes
(`landscape_probe.py`) plus vendor model-card research.

## TL;DR

The free-model landscape has rotated almost completely since FreeLLM's 2025-06
snapshot. **NVIDIA NIM is now the only verified-free backbone** — it serves the
flagship *Nemotron-3-Ultra-550B* plus several frontier MoE models for free behind
a free NVIDIA Developer API key. Most "free" tiers elsewhere (OpenRouter `:free`,
SambaNova, Cerebras, Mistral, DeepSeek, Zhipu, Arcee) are either retired,
paywalled, or rate/credit-gated.

## Live provider status (discovery)

| Provider | /models | Chat probe | Notes |
|---|---|---|---|
| **nvidia_nim** | ✅ 30 models | ✅ **6/9 OK** | The free backbone |
| openrouter | ✅ 477 models | ❌ 401 | key stale (`User not found`) |
| mistral | ✅ 51 models | ❌ 402 | needs subscription |
| dashscope | ✅ 115 models | ❌ 403 | qwen3.5 access denied |
| zhipu | ✅ 13 models | ❌ 429 | insufficient balance |
| arcee | ✅ 6 models | ❌ 402 | insufficient credits |
| sambanova | ✅ 4 models | ❌ 401 | invalid key |
| hyperbolic | ✅ 5 models | ❌ 404 | endpoints removed |
| cerebras | ✅ 2 models | ❌ 402 | now paywalled |
| deepseek | ✅ 2 models | ❌ 402 | insufficient balance |
| groq / together / deepinfra / nebius / siliconflow / novita / moonshot / minimax / stepfun / xai / gemini / fireworks / cohere / github / ai21 / replicate | ❌ | — | stale/invalid keys or suspended |

## Verified working models (live, free — NVIDIA NIM)

| Rank | Model | Params (total/active) | Context | TTFT |
|---|---|---|---|---|
| 1 | `nvidia/nemotron-3-ultra-550b-a55b` | 550B / 55B MoE | 256K (→1M) | 0.60s |
| 2 | `mistralai/mistral-large-4-1t-a52b` | 1T / 52B MoE | 1M | 0.64s |
| 3 | `nvidia/nemotron-3.5-super-vl-120b-a12b` | 120B / 12B MoE | 128K | 0.49s |
| 4 | `stepfun-ai/step-5-preview` | ~1T (est.) | 128K (est.) | 0.58s |
| 5 | `nvidia/nemotron-3-nano-omni-30b-a3b-reasoning` | 30B / 3B MoE | 128K | 0.32s |
| 6 | `moonshotai/kimi-k3.1-pro` | 2.8T / 104B MoE | 1M | 17.2s (slow) |

## Full 2026 model inventory (size-ordered)

### Tier 1 — flagship free (≥400B, verified or authoritative)

- **NVIDIA Nemotron-3-Ultra-550B** — 550B/55B MoE, 256K–1M ctx. Free on NIM + OpenRouter `:free`. *The* free frontier model.
- **Mistral Large 4** — 1T/52B MoE, 1M ctx. Free on NIM (preview).
- **Kimi K3 / K3.1-Pro** — 2.8T/104B MoE, 1M ctx. NIM + Arcee.
- **DeepSeek V4 Pro** — 1.6T/49B MoE, 1M ctx. DeepSeek platform (credit-gated).
- **Qwen3.5-397B-A17B** — 397B/17B MoE, 256K. DashScope + OpenRouter.
- **GLM-5.3 / 5.4** — ~750B/40B MoE, 1M ctx. Zhipu + SambaNova + Arcee.
- **Qwen3-Coder-480B-A35B** — 480B/35B MoE. Hyperbolic (endpoint removed).
- **MiniMax M3.1 Flash** — 428B/23B MoE, 1M ctx. NIM + SambaNova.
- **Hermes 4 405B** — 405B dense. OpenRouter (paid).
- **Beam 1.0 501B** — 501B/23B MoE. OpenRouter (paid).

### Tier 2 — mid-size free (~100–400B)

- **Nemotron-3.5-Super-VL-120B** — 120B/12B MoE, vision. NIM + OpenRouter `:free`.
- **gpt-oss-120b** (OpenAI) — 120B. Cerebras/SambaNova (now paywalled).
- **Qwen3.5-122B-A10B** — 122B/10B MoE, 256K. DashScope.
- **Qwen3.8-2.4T-A95B** — 95B/2.4T hybrid. DashScope.

### Tier 3 — small free (≤70B)

- **Gemma 4 31B / 26B** — OpenRouter `:free`.
- **Nemotron-3-Nano-Omni-30B** — 30B/3B reasoning. NIM + OpenRouter `:free`.
- **Nemotron-3.5-Lightning-30B** — 30B/3B. NIM + OpenRouter `:free`.
- **Llama-3.3-70B-Instruct** — 70B. Hyperbolic.
- **Qwen-3.8-27B** — 27B. Cerebras.
- **Ministral 14B / Mistral Small** — Mistral (subscription-gated).

## OpenRouter `:free` tier (authoritative 2026 list)

```
nvidia/nemotron-3-ultra-550b-a55b:free        (550B)
nvidia/nemotron-3.5-super-vl:free             (120B)
nvidia/nemotron-3.5-lightning:free            (30B)
nvidia/nemotron-3-nano-omni-30b-a3b-reasoning:free  (30B)
google/gemma-4-31b-it:free                    (31B)
google/gemma-4-26b-a4b-it:free                (26B)
liquid/lfm-3-1.7b:free                        (1.7B)
baidu/ernie-5.5-flash-preview:free
particle-ai/particle-1:free
recursive/flint-v1.0:free
```

*Retired from `:free` since 2025-06*: gpt-oss-120b:free, gpt-oss-20b:free,
qwen3-next-80b:free, hermes-3-405b:free, nemotron-3-super-120b:free,
nemotron-3-nano-30b:free, glm-4.5-air:free, llama-3.3-70b:free, etc.
(now in `DeadModels`).

## Prioritization (size × ability × availability)

1. **Nemotron-3-Ultra-550B** — best free size/ability AND available (NIM + OpenRouter).
2. **Mistral Large 4** — largest free (1T MoE), available on NIM.
3. **Kimi K3.1-Pro** — largest absolute (2.8T), NIM but high latency.
4. **Nemotron-3.5-Super-VL-120B** — fast + vision, available.
5. **Nemotron-3-Nano-Omni-30B** — fastest TTFT, reasoning, available.
6. Everything else — unfunded/disabled BY DECISION under the NIM-only standing state; kept in `KNOWN_MODELS`
   only as inert inventory — they do not re-enter ranking unless Robert reverses the decision; the code staying multi-provider is not a defect.

## What was rebuilt

- `internal/engine/known_models.go` — `KnownModels` rewritten to 2026 specs
  (46 models); `DeadModels` updated with retired `:free` models; `GlobalExclusions`
  fixed (was wrongly excluding **all** `:free` models and **all** `nemotron-3*`
  models, i.e. the flagship free model); fuzzy estimator updated.
- `internal/engine/benchmarker.go` — added `deepseek` to discovery list (removed
  dead `nebius`).
- `known_models.py` — synced to match (46 models), estimator + prefix list updated.
- New tools: `landscape_probe.py` (discover/probe), `landscape_probe_targets.json`,
  `landscape_discovery.json`, `landscape_probe_results.json`.

## Caveats

- Params for a few newest models (`step-5-preview`) are estimates; native context
  figures vary by host (NVIDIA serves Nemotron-3-Ultra at 256K native).
- OpenRouter key in the environment is stale (`User not found`); the `:free` list
  above is authoritative from the live catalog, not a working probe.
