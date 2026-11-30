"""
Known Good Models -- authoritative specs for models that don't self-report.

Providers frequently omit parameter counts and context window sizes from
their API metadata. This file is the single source of truth for model
specifications that the Control Panel uses to ensure these models are
always ranked correctly.

Update this dictionary as new frontier/free models are discovered.
"""

# key: freellm_model string (as it appears in config/API calls)
# values: params (billions), ctx (tokens), provider

KNOWN_MODELS = {
    # -- NVIDIA NIM (nvidia) -- verified free prototype endpoints (2026-11) --
    "nvidia/nvidia/nemotron-3-ultra-550b-a55b": {
        "params": 550,
        "ctx": 262144,
        "provider": "nvidia",
    },
    "nvidia/nvidia/nemotron-3.5-super-vl-120b-a12b": {
        "params": 120,
        "ctx": 128000,
        "provider": "nvidia",
    },
    "nvidia/nvidia/nemotron-3-nano-omni-30b-a3b-reasoning": {
        "params": 30,
        "ctx": 128000,
        "provider": "nvidia",
    },
    "nvidia/nvidia/nemotron-3.5-lightning-30b-a3b": {
        "params": 30,
        "ctx": 128000,
        "provider": "nvidia",
    },
    "nvidia/mistralai/mistral-large-4-1t-a52b": {
        "params": 1000,
        "ctx": 1000000,
        "provider": "nvidia",
    },
    "nvidia/moonshotai/kimi-k3.1-pro": {
        "params": 2800,
        "ctx": 1000000,
        "provider": "nvidia",
    },
    "nvidia/minimaxai/minimax-m3.1-flash": {
        "params": 428,
        "ctx": 1000000,
        "provider": "nvidia",
    },
    "nvidia/stepfun-ai/step-5-preview": {
        "params": 1000,
        "ctx": 128000,
        "provider": "nvidia",
    },
    "nvidia/z-ai/glm-5.3-flash": {"params": 750, "ctx": 1000000, "provider": "nvidia"},
    "nvidia/google/gemma-3-12b-it": {"params": 12, "ctx": 128000, "provider": "nvidia"},
    # -- OpenRouter :free tier (verified 2026-11) --
    "openrouter/nvidia/nemotron-3-ultra-550b-a55b:free": {
        "params": 550,
        "ctx": 262144,
        "provider": "openrouter",
    },
    "openrouter/nvidia/nemotron-3.5-super-vl:free": {
        "params": 120,
        "ctx": 128000,
        "provider": "openrouter",
    },
    "openrouter/nvidia/nemotron-3.5-lightning:free": {
        "params": 30,
        "ctx": 128000,
        "provider": "openrouter",
    },
    "openrouter/nvidia/nemotron-3-nano-omni-30b-a3b-reasoning:free": {
        "params": 30,
        "ctx": 128000,
        "provider": "openrouter",
    },
    "openrouter/google/gemma-4-31b-it:free": {
        "params": 31,
        "ctx": 262144,
        "provider": "openrouter",
    },
    "openrouter/google/gemma-4-26b-a4b-it:free": {
        "params": 26,
        "ctx": 262144,
        "provider": "openrouter",
    },
    "openrouter/nousresearch/hermes-4-405b": {
        "params": 405,
        "ctx": 131072,
        "provider": "openrouter",
    },
    "openrouter/reflection/beam-1.0-501b-a23b": {
        "params": 501,
        "ctx": 131072,
        "provider": "openrouter",
    },
    "openrouter/qwen/qwen3.5-397b-a17b": {
        "params": 397,
        "ctx": 262144,
        "provider": "openrouter",
    },
    "openrouter/openai/gpt-oss-120b": {
        "params": 120,
        "ctx": 131072,
        "provider": "openrouter",
    },
    # -- DashScope (Alibaba Qwen) --
    "dashscope/qwen3.5-397b-a17b": {
        "params": 397,
        "ctx": 262144,
        "provider": "dashscope",
    },
    "dashscope/qwen3.5-122b-a10b": {
        "params": 122,
        "ctx": 262144,
        "provider": "dashscope",
    },
    "dashscope/qwen3.8-2.4t-a95b": {
        "params": 95,
        "ctx": 262144,
        "provider": "dashscope",
    },
    # -- Zhipu AI (GLM) --
    "zhipu/glm-5.4": {"params": 750, "ctx": 1000000, "provider": "zhipu"},
    "zhipu/glm-5.3": {"params": 750, "ctx": 1000000, "provider": "zhipu"},
    "zhipu/glm-5.2": {"params": 750, "ctx": 1000000, "provider": "zhipu"},
    # -- DeepSeek platform --
    "deepseek/deepseek-v4-pro": {
        "params": 1600,
        "ctx": 1000000,
        "provider": "deepseek",
    },
    "deepseek/deepseek-flash": {"params": 284, "ctx": 1000000, "provider": "deepseek"},
    # -- Arcee (resells deepseek/kimi/glm) --
    "arcee/deepseek/deepseek-v4.1-flash": {
        "params": 284,
        "ctx": 1000000,
        "provider": "arcee",
    },
    "arcee/moonshotai/kimi-k3.1-pro": {
        "params": 2800,
        "ctx": 1000000,
        "provider": "arcee",
    },
    "arcee/moonshotai/kimi-k3": {"params": 2800, "ctx": 1000000, "provider": "arcee"},
    "arcee/zai-org/glm-5.3": {"params": 750, "ctx": 1000000, "provider": "arcee"},
    # -- SambaNova --
    "sambanova/GLM-5.3": {"params": 750, "ctx": 1000000, "provider": "sambanova"},
    "sambanova/MiniMax-M3.1-Flash": {
        "params": 428,
        "ctx": 1000000,
        "provider": "sambanova",
    },
    "sambanova/gpt-oss-120b": {"params": 120, "ctx": 131072, "provider": "sambanova"},
    "sambanova/gemma-4-31B-it": {"params": 31, "ctx": 262144, "provider": "sambanova"},
    # -- Cerebras --
    "cerebras/gpt-oss-120b": {"params": 120, "ctx": 131072, "provider": "cerebras"},
    "cerebras/qwen-3.8-27b": {"params": 27, "ctx": 131072, "provider": "cerebras"},
    # -- Hyperbolic --
    "hyperbolic/Qwen/Qwen3-Coder-480B-A35B-Instruct": {
        "params": 480,
        "ctx": 131072,
        "provider": "hyperbolic",
    },
    "hyperbolic/meta-llama/Llama-3.3-70B-Instruct": {
        "params": 70,
        "ctx": 131072,
        "provider": "hyperbolic",
    },
    # -- Mistral La Plateforme --
    "mistral/mistral-large-latest": {
        "params": 1000,
        "ctx": 1000000,
        "provider": "mistral",
    },
    "mistral/mistral-medium-latest": {
        "params": 1000,
        "ctx": 1000000,
        "provider": "mistral",
    },
    "mistral/mistral-small-latest": {
        "params": 21,
        "ctx": 128000,
        "provider": "mistral",
    },
    "mistral/ministral-14b-latest": {
        "params": 14,
        "ctx": 128000,
        "provider": "mistral",
    },
    "mistral/codestral-latest": {"params": 21, "ctx": 256000, "provider": "mistral"},
    # -- OpenAI --
    "openai/gpt-oss-20b": {"params": 20, "ctx": 131072, "provider": "openai"},
    # -- Shared free-tier routes (cline/kilo/opencode/fastrouter, 2026-11) --
    "cline/nvidia/nemotron-3-ultra-550b-a55b:free": {
        "params": 550,
        "ctx": 1000000,
        "provider": "cline",
    },
    "kilo/nvidia/nemotron-3-ultra-550b-a55b:free": {
        "params": 550,
        "ctx": 1000000,
        "provider": "kilo",
    },
    "kilo/reflection/beam-free": {"params": 501, "ctx": 1048576, "provider": "kilo"},
    "kilo/particle-ai/particle-1:free": {
        "params": 0,
        "ctx": 1048576,
        "provider": "kilo",
    },
    "kilo/baidu/ernie-5.5-flash-preview:free": {
        "params": 0,
        "ctx": 1024000,
        "provider": "kilo",
    },
    "kilo/recursive/flint-v1.0:free": {"params": 0, "ctx": 262144, "provider": "kilo"},
    "opencode/deepseek-v4-flash-free": {
        "params": 284,
        "ctx": 1000000,
        "provider": "opencode",
    },
    "opencode/nemotron-3-ultra-free": {
        "params": 550,
        "ctx": 1000000,
        "provider": "opencode",
    },
    "opencode/muse-spark-1.3-contributor-free": {
        "params": 0,
        "ctx": 1048576,
        "provider": "opencode",
    },
    "opencode/muse-spark-1.2-contributor-free": {
        "params": 0,
        "ctx": 1048576,
        "provider": "opencode",
    },
    "opencode/mimo-v2.5-free": {"params": 0, "ctx": 200000, "provider": "opencode"},
    "opencode/nemotron-3.5-lightning-free": {
        "params": 30,
        "ctx": 262144,
        "provider": "opencode",
    },
    "opencode/ling-3.0-flash-fin-free": {
        "params": 0,
        "ctx": 262144,
        "provider": "opencode",
    },
    "fastrouter/openai/gpt-oss-120b:free": {
        "params": 120,
        "ctx": 131072,
        "provider": "fastrouter",
    },
    "fastrouter/openai/gpt-oss-20b:free": {
        "params": 20,
        "ctx": 131072,
        "provider": "fastrouter",
    },
    "fastrouter/nvidia/nemotron-3-super:free": {
        "params": 120,
        "ctx": 262144,
        "provider": "fastrouter",
    },
    "fastrouter/nvidia/nemotron-3-nano-30b:free": {
        "params": 30,
        "ctx": 1048576,
        "provider": "fastrouter",
    },
    "fastrouter/sarvam/sarvam-105b:free": {
        "params": 105,
        "ctx": 131072,
        "provider": "fastrouter",
    },
    "fastrouter/google/gemma4-26b:free": {
        "params": 26,
        "ctx": 262144,
        "provider": "fastrouter",
    },
}


def estimate_unknown_model(model_id: str) -> dict | None:
    """Fuzzy fallback estimator for unknown frontier models to calculate score."""
    lower = model_id.lower()
    # Nemotron 3 family
    if "nemotron" in lower:
        if "ultra" in lower or "550b" in lower:
            return {"params": 550, "ctx": 262144, "provider": "nvidia"}
        if "super" in lower or "120b" in lower:
            return {"params": 120, "ctx": 128000, "provider": "nvidia"}
        if "nano" in lower:
            return {"params": 30, "ctx": 128000, "provider": "nvidia"}
        return {"params": 120, "ctx": 128000, "provider": "nvidia"}
    # DeepSeek
    if "deepseek" in lower:
        if "v4-pro" in lower or "v4.1" in lower:
            return {"params": 1600, "ctx": 1000000, "provider": ""}
        if "v4" in lower or "flash" in lower:
            return {"params": 284, "ctx": 1000000, "provider": ""}
        if "reasoner" in lower or "v3" in lower or "chat" in lower:
            return {"params": 671, "ctx": 65536, "provider": ""}
        if "r1-distill-qwen-32" in lower or "distill-qwen-32" in lower:
            return {"params": 32, "ctx": 32000, "provider": ""}
        if "r1-distill-llama-70" in lower or "distill-llama-70" in lower:
            return {"params": 70, "ctx": 64000, "provider": ""}
    # GLM / Zhipu
    if (
        "glm-5" in lower
        or "glm-4.5" in lower
        or "glm-4.6" in lower
        or "glm-4.7" in lower
    ):
        return {"params": 750, "ctx": 1000000, "provider": "zhipu"}
    # Kimi / Moonshot
    if "kimi" in lower:
        if "k3" in lower:
            return {"params": 2800, "ctx": 1000000, "provider": "moonshot"}
        return {"params": 1000, "ctx": 128000, "provider": "moonshot"}
    # MiniMax
    if "minimax" in lower:
        return {"params": 428, "ctx": 1000000, "provider": "minimax"}
    # Mistral large/medium (MoE)
    if "mistral-large" in lower or "mistral-medium" in lower:
        return {"params": 1000, "ctx": 1000000, "provider": "mistral"}
    # Gemini
    if "gemini" in lower:
        if "pro" in lower:
            return {"params": 200, "ctx": 2000000, "provider": "gemini"}
        if "flash" in lower or "lite" in lower:
            return {"params": 20, "ctx": 1000000, "provider": "gemini"}
    # Gemma 4
    if "gemma-4" in lower:
        return {"params": 31, "ctx": 262144, "provider": ""}
    # Claude
    if "claude" in lower:
        if "opus" in lower:
            return {"params": 300, "ctx": 200000, "provider": "anthropic"}
        if "sonnet" in lower:
            return {"params": 175, "ctx": 200000, "provider": "anthropic"}
        if "haiku" in lower:
            return {"params": 15, "ctx": 200000, "provider": "anthropic"}
    # GPT / o-series
    if (
        "gpt" in lower
        or "o1" in lower
        or "o3" in lower
        or "o4" in lower
        or "o-" in lower
    ):
        if "mini" in lower:
            return {"params": 8, "ctx": 128000, "provider": "openai"}
        if "gpt-4o" in lower or "gpt-4-turbo" in lower:
            return {"params": 175, "ctx": 128000, "provider": "openai"}
        if "oss-120" in lower:
            return {"params": 120, "ctx": 131072, "provider": "openai"}
        if "o1" in lower:
            return {"params": 200, "ctx": 200000, "provider": "openai"}
    # Qwen Max/Plus/Turbo
    if "qwen" in lower:
        if "397b" in lower or "3.5-397" in lower:
            return {"params": 397, "ctx": 262144, "provider": ""}
        if "122b" in lower or "3.5-122" in lower:
            return {"params": 122, "ctx": 262144, "provider": ""}
        if "coder-480" in lower:
            return {"params": 480, "ctx": 131072, "provider": ""}
        if "max" in lower:
            return {"params": 300, "ctx": 32000, "provider": ""}
        if "plus" in lower:
            return {"params": 72, "ctx": 32000, "provider": ""}
        if "turbo" in lower:
            return {"params": 14, "ctx": 32000, "provider": ""}
    return None


def lookup(freellm_model: str) -> dict | None:
    """Look up a model by its full freellm model string.

    Tries: exact match, then stripping provider prefix, then tail match, then fuzzy estimate.
    Returns {"params": int, "ctx": int, "provider": str} or None.
    """
    # Exact match
    if freellm_model in KNOWN_MODELS:
        return KNOWN_MODELS[freellm_model]

    # Try stripping provider prefixes
    for prefix in (
        "openrouter/",
        "nvidia_nim/",
        "github/",
        "groq/",
        "together/",
        "deepinfra/",
        "cerebras/",
        "huggingface/",
        "ollama/",
        "openai/",
        "lm_studio/",
        "gemini/",
        "mistral/",
        "codestral/",
        "cohere/",
        "sambanova/",
        "fireworks/",
        "hyperbolic/",
        "nebius/",
        "cloudflare/",
        "opencode_zen/",
        "nvidia/",
        "siliconflow/",
        "novita/",
        "deepseek/",
        "ai21/",
        "replicate/",
        "dashscope/",
        "minimax/",
        "moonshot/",
        "stepfun/",
        "zhipu/",
        "internlm/",
        "arcee/",
        "perplexity/",
        "xai/",
        "hunyuan/",
        "cline/",
        "kilo/",
        "fastrouter/",
        "ollama-cloud/",
        "opencode/",
        "opencode-go/",
        "llm7/",
        "qoder/",
        "zenmux/",
        "crofai/",
        "routeway/",
        "tokenrouter/",
        "anyapi/",
        "bai/",
        "openmodel/",
    ):
        if freellm_model.startswith(prefix):
            stripped = freellm_model[len(prefix) :]
            if stripped in KNOWN_MODELS:
                return KNOWN_MODELS[stripped]
            # Try the reverse: the stripped name might match a key that uses
            # a different prefix
            for known_id, info in KNOWN_MODELS.items():
                if known_id.endswith("/" + stripped) or known_id.endswith(stripped):
                    return info

    # Tail match: model_id ends with a known key
    model_tail = freellm_model.split("/")[-1] if "/" in freellm_model else freellm_model
    for known_id, info in KNOWN_MODELS.items():
        known_tail = known_id.split("/")[-1] if "/" in known_id else known_id
        if model_tail == known_tail:
            return info
        if freellm_model.endswith(known_tail):
            return info

    # Fuzzy estimation fallback
    return estimate_unknown_model(freellm_model)


def add_model(freellm_model: str, params: int, ctx: int, provider: str):
    """Add or update a model in the known models dict at runtime."""
    KNOWN_MODELS[freellm_model] = {"params": params, "ctx": ctx, "provider": provider}


def remove_model(freellm_model: str):
    """Remove a model from the known models dict at runtime."""
    KNOWN_MODELS.pop(freellm_model, None)


def all_models() -> dict:
    """Return the full known models dictionary."""
    return dict(KNOWN_MODELS)
