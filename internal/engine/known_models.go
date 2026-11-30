package engine

import (
	"regexp"
	"strconv"
	"strings"
	"sync"
)

// runtimeDeadMu protects runtime-registered dead models
var runtimeDeadMu sync.RWMutex
var runtimeDeadModels = map[string]bool{}

// ExplicitSizePattern matches parameter sizes that are clearly part of the
// model name (e.g., "-8b", "-70b", "_7b") not version numbers like "3.1".
var ExplicitSizePattern = regexp.MustCompile(`(?:[-_/])([0-9]+)[bB](?:[-_]|$)`)

type ModelSpec struct {
	Params   int    `json:"params"`
	Ctx      int    `json:"ctx"`
	Provider string `json:"provider"`
}

// KnownModels is the single source of truth for model specs that providers do
// not self-report. Key format: "<provider>/<api-model-id>". The provider prefix
// matches the freellm provider name (used to resolve API keys); the api-model-id
// is the exact string the provider's OpenAI-compatible endpoint expects.
//
// Rebuilt 2026-11 from live /models discovery + vendor model cards. Params =
// total parameters (MoE total); Ctx = native context window in tokens.
var KnownModels = map[string]ModelSpec{
	// --- NVIDIA NIM (nvidia_nim) — the verified free backbone (2026-11) ---
	// Free prototype endpoints on integrate.api.nvidia.com; all verified alive.
	"nvidia_nim/nvidia/nemotron-3-ultra-550b-a55b":             {Params: 550, Ctx: 262144, Provider: "nvidia_nim"},
	"nvidia_nim/nvidia/nemotron-3.5-super-vl-120b-a12b":        {Params: 120, Ctx: 128000, Provider: "nvidia_nim"},
	"nvidia_nim/nvidia/nemotron-3-nano-omni-30b-a3b-reasoning": {Params: 30, Ctx: 128000, Provider: "nvidia_nim"},
	"nvidia_nim/nvidia/nemotron-3.5-lightning-30b-a3b":         {Params: 30, Ctx: 128000, Provider: "nvidia_nim"},
	"nvidia_nim/mistralai/mistral-large-4-1t-a52b":             {Params: 1000, Ctx: 1000000, Provider: "nvidia_nim"},
	"nvidia_nim/moonshotai/kimi-k3.1-pro":                      {Params: 2800, Ctx: 1000000, Provider: "nvidia_nim"},
	"nvidia_nim/minimaxai/minimax-m3.1-flash":                  {Params: 428, Ctx: 1000000, Provider: "nvidia_nim"},
	"nvidia_nim/stepfun-ai/step-5-preview":                     {Params: 1000, Ctx: 128000, Provider: "nvidia_nim"},
	"nvidia_nim/z-ai/glm-5.3-flash":                            {Params: 750, Ctx: 1000000, Provider: "nvidia_nim"},
	"nvidia_nim/google/gemma-3-12b-it":                         {Params: 12, Ctx: 128000, Provider: "nvidia_nim"},

	// --- OpenRouter :free tier (verified 2026-11) ---
	"openrouter/nvidia/nemotron-3-ultra-550b-a55b:free":             {Params: 550, Ctx: 262144, Provider: "openrouter"},
	"openrouter/nvidia/nemotron-3.5-super-vl:free":                  {Params: 120, Ctx: 128000, Provider: "openrouter"},
	"openrouter/nvidia/nemotron-3.5-lightning:free":                 {Params: 30, Ctx: 128000, Provider: "openrouter"},
	"openrouter/nvidia/nemotron-3-nano-omni-30b-a3b-reasoning:free": {Params: 30, Ctx: 128000, Provider: "openrouter"},
	"openrouter/google/gemma-4-31b-it:free":                         {Params: 31, Ctx: 262144, Provider: "openrouter"},
	"openrouter/google/gemma-4-26b-a4b-it:free":                     {Params: 26, Ctx: 262144, Provider: "openrouter"},

	// --- OpenRouter (large open-weight, non-free) ---
	"openrouter/nousresearch/hermes-4-405b":    {Params: 405, Ctx: 131072, Provider: "openrouter"},
	"openrouter/reflection/beam-1.0-501b-a23b": {Params: 501, Ctx: 131072, Provider: "openrouter"},
	"openrouter/qwen/qwen3.5-397b-a17b":        {Params: 397, Ctx: 262144, Provider: "openrouter"},
	"openrouter/openai/gpt-oss-120b":           {Params: 120, Ctx: 131072, Provider: "openrouter"},

	// --- DashScope (Alibaba Qwen) ---
	"dashscope/qwen3.5-397b-a17b": {Params: 397, Ctx: 262144, Provider: "dashscope"},
	"dashscope/qwen3.5-122b-a10b": {Params: 122, Ctx: 262144, Provider: "dashscope"},
	"dashscope/qwen3.8-2.4t-a95b": {Params: 95, Ctx: 262144, Provider: "dashscope"},

	// --- Zhipu AI (GLM) ---
	"zhipu/glm-5.4": {Params: 750, Ctx: 1000000, Provider: "zhipu"},
	"zhipu/glm-5.3": {Params: 750, Ctx: 1000000, Provider: "zhipu"},
	"zhipu/glm-5.2": {Params: 750, Ctx: 1000000, Provider: "zhipu"},

	// --- DeepSeek platform ---
	"deepseek/deepseek-v4-pro": {Params: 1600, Ctx: 1000000, Provider: "deepseek"},
	"deepseek/deepseek-flash":  {Params: 284, Ctx: 1000000, Provider: "deepseek"},

	// --- Arcee (resells deepseek/kimi/glm) ---
	"arcee/deepseek/deepseek-v4.1-flash": {Params: 284, Ctx: 1000000, Provider: "arcee"},
	"arcee/moonshotai/kimi-k3.1-pro":     {Params: 2800, Ctx: 1000000, Provider: "arcee"},
	"arcee/moonshotai/kimi-k3":           {Params: 2800, Ctx: 1000000, Provider: "arcee"},
	"arcee/zai-org/glm-5.3":              {Params: 750, Ctx: 1000000, Provider: "arcee"},

	// --- SambaNova ---
	"sambanova/GLM-5.3":            {Params: 750, Ctx: 1000000, Provider: "sambanova"},
	"sambanova/MiniMax-M3.1-Flash": {Params: 428, Ctx: 1000000, Provider: "sambanova"},
	"sambanova/gpt-oss-120b":       {Params: 120, Ctx: 131072, Provider: "sambanova"},
	"sambanova/gemma-4-31B-it":     {Params: 31, Ctx: 262144, Provider: "sambanova"},

	// --- Cerebras ---
	"cerebras/gpt-oss-120b": {Params: 120, Ctx: 131072, Provider: "cerebras"},
	"cerebras/qwen-3.8-27b": {Params: 27, Ctx: 131072, Provider: "cerebras"},

	// --- Hyperbolic ---
	"hyperbolic/Qwen/Qwen3-Coder-480B-A35B-Instruct": {Params: 480, Ctx: 131072, Provider: "hyperbolic"},
	"hyperbolic/meta-llama/Llama-3.3-70B-Instruct":   {Params: 70, Ctx: 131072, Provider: "hyperbolic"},

	// --- Mistral La Plateforme ---
	"mistral/mistral-large-latest":  {Params: 1000, Ctx: 1000000, Provider: "mistral"},
	"mistral/mistral-medium-latest": {Params: 1000, Ctx: 1000000, Provider: "mistral"},
	"mistral/mistral-small-latest":  {Params: 21, Ctx: 128000, Provider: "mistral"},
	"mistral/ministral-14b-latest":  {Params: 14, Ctx: 128000, Provider: "mistral"},
	"mistral/codestral-latest":      {Params: 21, Ctx: 256000, Provider: "mistral"},

	// --- OpenAI ---
	"openai/gpt-oss-20b": {Params: 20, Ctx: 131072, Provider: "openai"},

	// --- Shared free-tier routes (cline/kilo/opencode/fastrouter, 2026-11) ---
	// cline + kilo proxy OpenRouter :free and add a few extras; opencode zen
	// and fastrouter expose their own free sets.
	"cline/nvidia/nemotron-3-ultra-550b-a55b:free": {Params: 550, Ctx: 1000000, Provider: "cline"},
	"kilo/nvidia/nemotron-3-ultra-550b-a55b:free":  {Params: 550, Ctx: 1000000, Provider: "kilo"},
	"kilo/reflection/beam-free":                    {Params: 501, Ctx: 1048576, Provider: "kilo"},
	"kilo/particle-ai/particle-1:free":             {Params: 0, Ctx: 1048576, Provider: "kilo"},
	"kilo/baidu/ernie-5.5-flash-preview:free":      {Params: 0, Ctx: 1024000, Provider: "kilo"},
	"kilo/recursive/flint-v1.0:free":               {Params: 0, Ctx: 262144, Provider: "kilo"},
	"opencode/deepseek-v4-flash-free":              {Params: 284, Ctx: 1000000, Provider: "opencode"},
	"opencode/nemotron-3-ultra-free":               {Params: 550, Ctx: 1000000, Provider: "opencode"},
	"opencode/muse-spark-1.3-contributor-free":     {Params: 0, Ctx: 1048576, Provider: "opencode"},
	"opencode/muse-spark-1.2-contributor-free":     {Params: 0, Ctx: 1048576, Provider: "opencode"},
	"opencode/mimo-v2.5-free":                      {Params: 0, Ctx: 200000, Provider: "opencode"},
	"opencode/nemotron-3.5-lightning-free":         {Params: 30, Ctx: 262144, Provider: "opencode"},
	"opencode/ling-3.0-flash-fin-free":             {Params: 0, Ctx: 262144, Provider: "opencode"},
	"fastrouter/openai/gpt-oss-120b:free":          {Params: 120, Ctx: 131072, Provider: "fastrouter"},
	"fastrouter/openai/gpt-oss-20b:free":           {Params: 20, Ctx: 131072, Provider: "fastrouter"},
	"fastrouter/nvidia/nemotron-3-super:free":      {Params: 120, Ctx: 262144, Provider: "fastrouter"},
	"fastrouter/nvidia/nemotron-3-nano-30b:free":   {Params: 30, Ctx: 1048576, Provider: "fastrouter"},
	"fastrouter/sarvam/sarvam-105b:free":           {Params: 105, Ctx: 131072, Provider: "fastrouter"},
	"fastrouter/google/gemma4-26b:free":            {Params: 26, Ctx: 262144, Provider: "fastrouter"},
}

func LookupKnownModel(modelID string) (ModelSpec, bool) {
	if spec, ok := KnownModels[modelID]; ok {
		return spec, true
	}
	for id, spec := range KnownModels {
		if strings.HasSuffix(modelID, id) || strings.HasSuffix(id, modelID) {
			return spec, true
		}
	}

	// Dynamic fallback estimator for Go
	lower := strings.ToLower(modelID)
	// Nemotron 3 family
	if strings.Contains(lower, "nemotron") {
		if strings.Contains(lower, "ultra") || strings.Contains(lower, "550b") {
			return ModelSpec{Params: 550, Ctx: 262144, Provider: "nvidia"}, true
		}
		if strings.Contains(lower, "super") || strings.Contains(lower, "120b") {
			return ModelSpec{Params: 120, Ctx: 128000, Provider: "nvidia"}, true
		}
		if strings.Contains(lower, "nano") {
			return ModelSpec{Params: 30, Ctx: 128000, Provider: "nvidia"}, true
		}
		return ModelSpec{Params: 120, Ctx: 128000, Provider: "nvidia"}, true
	}
	// DeepSeek
	if strings.Contains(lower, "deepseek") {
		if strings.Contains(lower, "v4-pro") || strings.Contains(lower, "v4.1") {
			return ModelSpec{Params: 1600, Ctx: 1000000}, true
		}
		if strings.Contains(lower, "v4") || strings.Contains(lower, "flash") {
			return ModelSpec{Params: 284, Ctx: 1000000}, true
		}
		if strings.Contains(lower, "reasoner") || strings.Contains(lower, "v3") || strings.Contains(lower, "chat") {
			return ModelSpec{Params: 671, Ctx: 65536}, true
		}
		if strings.Contains(lower, "r1-distill-qwen-32") || strings.Contains(lower, "distill-qwen-32") {
			return ModelSpec{Params: 32, Ctx: 32000}, true
		}
		if strings.Contains(lower, "r1-distill-llama-70") || strings.Contains(lower, "distill-llama-70") {
			return ModelSpec{Params: 70, Ctx: 64000}, true
		}
	}
	// GLM / Zhipu
	if strings.Contains(lower, "glm-5") || strings.Contains(lower, "glm-4.5") ||
		strings.Contains(lower, "glm-4.6") || strings.Contains(lower, "glm-4.7") {
		return ModelSpec{Params: 750, Ctx: 1000000, Provider: "zhipu"}, true
	}
	// Kimi / Moonshot
	if strings.Contains(lower, "kimi") {
		if strings.Contains(lower, "k3") {
			return ModelSpec{Params: 2800, Ctx: 1000000, Provider: "moonshot"}, true
		}
		return ModelSpec{Params: 1000, Ctx: 128000, Provider: "moonshot"}, true
	}
	// MiniMax
	if strings.Contains(lower, "minimax") {
		return ModelSpec{Params: 428, Ctx: 1000000, Provider: "minimax"}, true
	}
	// Mistral large/medium (MoE)
	if strings.Contains(lower, "mistral-large") || strings.Contains(lower, "mistral-medium") {
		return ModelSpec{Params: 1000, Ctx: 1000000, Provider: "mistral"}, true
	}
	// Gemma 4
	if strings.Contains(lower, "gemma-4") {
		return ModelSpec{Params: 31, Ctx: 262144}, true
	}
	// Gemini
	if strings.Contains(lower, "gemini") {
		if strings.Contains(lower, "pro") {
			return ModelSpec{Params: 200, Ctx: 2000000, Provider: "gemini"}, true
		}
		if strings.Contains(lower, "flash") || strings.Contains(lower, "lite") {
			return ModelSpec{Params: 20, Ctx: 1000000, Provider: "gemini"}, true
		}
	}
	// Claude
	if strings.Contains(lower, "claude") {
		if strings.Contains(lower, "opus") {
			return ModelSpec{Params: 300, Ctx: 200000, Provider: "anthropic"}, true
		}
		if strings.Contains(lower, "sonnet") {
			return ModelSpec{Params: 175, Ctx: 200000, Provider: "anthropic"}, true
		}
		if strings.Contains(lower, "haiku") {
			return ModelSpec{Params: 15, Ctx: 200000, Provider: "anthropic"}, true
		}
	}
	// GPT / o-series
	if strings.Contains(lower, "gpt") || strings.Contains(lower, "o1") || strings.Contains(lower, "o3") || strings.Contains(lower, "o4") || strings.Contains(lower, "o-") {
		if strings.Contains(lower, "mini") {
			return ModelSpec{Params: 8, Ctx: 128000, Provider: "openai"}, true
		}
		if strings.Contains(lower, "gpt-4o") || strings.Contains(lower, "gpt-4-turbo") {
			return ModelSpec{Params: 175, Ctx: 128000, Provider: "openai"}, true
		}
		if strings.Contains(lower, "oss-120") {
			return ModelSpec{Params: 120, Ctx: 131072, Provider: "openai"}, true
		}
		if strings.Contains(lower, "o1") {
			return ModelSpec{Params: 200, Ctx: 200000, Provider: "openai"}, true
		}
	}
	// Qwen Max/Plus/Turbo
	if strings.Contains(lower, "qwen") {
		if strings.Contains(lower, "397b") || strings.Contains(lower, "3.5-397") {
			return ModelSpec{Params: 397, Ctx: 262144}, true
		}
		if strings.Contains(lower, "122b") || strings.Contains(lower, "3.5-122") {
			return ModelSpec{Params: 122, Ctx: 262144}, true
		}
		if strings.Contains(lower, "coder-480") {
			return ModelSpec{Params: 480, Ctx: 131072}, true
		}
		if strings.Contains(lower, "max") {
			return ModelSpec{Params: 300, Ctx: 32000}, true
		}
		if strings.Contains(lower, "plus") {
			return ModelSpec{Params: 72, Ctx: 32000}, true
		}
		if strings.Contains(lower, "turbo") {
			return ModelSpec{Params: 14, Ctx: 32000}, true
		}
	}

	return ModelSpec{}, false
}

// DeadModels - models known to be 404/dead. Lowercase keys for case-insensitive matching.
var DeadModels = map[string]bool{
	// Deprecated models that genuinely no longer exist
	"groq/llama-3.1-70b-versatile":      true,
	"groq/mixtral-8x7b-32768":           true,
	"01-ai/yi-large":                    true,
	"adept/fuyu-8b":                     true,
	"google/gemma-2b":                   true,
	"google/recurrentgemma-2b":          true,
	"deepseek-ai/deepseek-r1-0528-q8_0": true,
	"deepseek-ai/deepseek-v3-0324-fp8":  true,
	// OpenRouter :free models retired since the 2025-06 snapshot (verified gone 2026-11).
	// NOTE: gpt-oss-*:free are NOT here — fastrouter still serves them free.
	"nousresearch/hermes-3-llama-3.1-405b:free":                     true,
	"qwen/qwen3-next-80b-a3b-instruct:free":                         true,
	"z-ai/glm-4.5-air:free":                                         true,
	"meta-llama/llama-3.3-70b-instruct:free":                        true,
	"meta-llama/llama-3.2-3b-instruct:free":                         true,
	"liquid/lfm-2.5-1.2b-thinking:free":                             true,
	"liquid/lfm-2.5-1.2b-instruct:free":                             true,
	"cognitivecomputations/dolphin-mistral-24b-venice-edition:free": true,
	"qwen/qwen3-coder:free":                                         true,
	"nex-agi/nex-n2-pro:free":                                       true,
	"poolside/laguna-xs.2:free":                                     true,
	"poolside/laguna-m.1:free":                                      true,
	// DeepSeek R1 (superseded by V4 line)
	"deepseek-ai/deepseek-r1":      true,
	"deepseek/deepseek-r1":         true,
	"deepseek-r1":                  true,
	"DeepSeek-R1":                  true,
	"deepseek-ai/DeepSeek-R1-0528": true,
}

// RegisterDeadModel adds a model to the runtime dead-model registry.
// This is thread-safe and persists for the lifetime of the process.
func RegisterDeadModel(modelID string) {
	lower := strings.ToLower(modelID)
	runtimeDeadMu.Lock()
	runtimeDeadModels[lower] = true
	runtimeDeadMu.Unlock()
	// Also add to the static map for consistency
	DeadModels[modelID] = true
}

func IsDeadModel(modelID string) bool {
	lower := strings.ToLower(modelID)
	// Check runtime registry first
	runtimeDeadMu.RLock()
	if runtimeDeadModels[lower] {
		runtimeDeadMu.RUnlock()
		return true
	}
	runtimeDeadMu.RUnlock()
	// Check static registry
	for dead := range DeadModels {
		deadLower := strings.ToLower(dead)
		// Match exact, suffix, or contains for these specific problematic strings
		if lower == deadLower ||
			strings.HasSuffix(lower, "/"+deadLower) ||
			(len(deadLower) > 10 && strings.Contains(lower, deadLower)) {
			return true
		}
	}
	return false
}

var DeadProviders = map[string]bool{
	"nebius": true,
}

func IsDeadProvider(provider string) bool {
	lower := strings.ToLower(provider)
	if DeadProviders[lower] {
		return true
	}
	for dp := range DeadProviders {
		if strings.Contains(lower, dp) {
			return true
		}
	}
	return false
}

var GlobalExclusions = []string{
	// Non-chat model types
	"-base", "dummy", "whisper", "orpheus", "flux", "prompt-guard",
	"lyria", "dall", "sdxl", "stable-diffusion", "midjourney", "canopylabs",
	"tts", "asr", "image-gen", "embed", "nomic-embed", "nomic-embed-text",
	"text-embedding", "ocr", "voxtral", "moderation", "nemotron-parse",
	"nemoretriever", "bge-m3", "deplot", "kosmos-2", "nvclip",
	"nemotron-4-340b-reward", "reward", "ai-synthetic-video", "phi-3-vision",
	"labs-", "content-safety", "ising-calibration", "riva-translate",
	// Meta-router pseudo-models (explicit full ids only — do NOT exclude the
	// "model:free" suffix, which marks genuinely free models)
	"openrouter/free", "openrouter/auto", "openrouter/default",
	// Utility/non-chat
	"gliner", "sarvam", "laguna", "pii",
}

func IsExcluded(modelID string) bool {
	lower := strings.ToLower(modelID)
	for _, exc := range GlobalExclusions {
		if strings.Contains(lower, exc) {
			return true
		}
	}
	// Filter small models only if the parameter size is explicitly in the name.
	// Matches "-8b", "-70b", "_7b" (with separator), NOT "3.1" version numbers.
	sizeMatch := ExplicitSizePattern.FindStringSubmatch(lower)
	if len(sizeMatch) > 1 {
		params, err := strconv.Atoi(sizeMatch[1])
		if err == nil && params < 7 {
			return true
		}
	}
	return false
}

// StreamTimeoutProviders need longer streaming timeouts.
var StreamTimeoutProviders = map[string]bool{
	"nvidia_nim": true, "nvidia": true, "openrouter": true,
	"sambanova": true,
}

// IsSmallModel returns true if the model name contains a parameter size
// indicator (e.g., "8b", "70b") and it is less than 7B parameters.
// Models without a size indicator in their name are not filtered.
func IsSmallModel(modelID string) bool {
	re := regexp.MustCompile(`(?i)(\d+)\s*[bB]`)
	matches := re.FindStringSubmatch(modelID)
	if len(matches) < 2 {
		return false // no size indicator in name
	}
	params, err := strconv.Atoi(matches[1])
	if err != nil {
		return false
	}
	return params < 7
}

func NeedsStreamTimeout(provider string) bool {
	return StreamTimeoutProviders[strings.ToLower(provider)]
}
