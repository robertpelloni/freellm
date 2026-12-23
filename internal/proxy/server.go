package proxy

import (
	"bufio"
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"math/rand"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/xeipuuv/gojsonschema"
	"github.com/robertpelloni/freellm/internal/db"
	"github.com/robertpelloni/freellm/internal/engine"
)

type Gateway struct {
	Port int
	RankedModels engine.RankedModels
	mu sync.RWMutex
	Queue chan *RequestJob
	HighPriQueue chan *RequestJob
	MaxActive int
	DB *sql.DB
	PrimaryCount int
	Cache map[string][]byte
	cacheMu sync.RWMutex
	cooldownMu sync.Mutex
	providerCooldown map[string]time.Time // provider -> cooldown until
	providerSems     map[string]chan struct{} // per-provider concurrency semaphores
	upstreamSem      chan struct{}             // global upstream request limiter
	Redis *redis.Client
	ProviderURLs map[string]string // optional config overrides for completions endpoints
	providerMu sync.RWMutex
	Client *http.Client
	preflightCache map[string]preflightEntry
	preflightCacheMu sync.RWMutex
	cbRecoveryMu sync.Mutex
	cbLogMu sync.Mutex
	cbLogTime time.Time
	LastUsedModel string
	LastUsedProvider string
	A2A A2ARouter
	Sessions   *SessionTracker
	activeSem  chan struct{} // main proxy path concurrency semaphore (MaxActive)
	FanOutSize int           // number of parallel requests in fan-out
	ShuffleEnabled bool      // whether to shuffle models after successful request
	provenModels     map[string]bool // map of modelID+provider that have successfully worked
	provenMu         sync.RWMutex
	Events           chan RouterEvent // non-blocking activity stream for system tray / telemetry
}

// RouterEvent describes a single router activity event for tray/telemetry consumers.
type RouterEvent struct {
	Tag     string
	Message string
}

// String formats a RouterEvent for structured logs or stream injection.
func (e RouterEvent) String() string {
	tag := e.Tag
	if tag == "" {
		tag = "ROUTER"
	}
	return fmt.Sprintf("[freellm:%s] %s", tag, strings.TrimSpace(e.Message))
}

// EmitRouterEvent sends an activity event without blocking request routing.
func (g *Gateway) EmitRouterEvent(tag, message string) {
	if g == nil || g.Events == nil {
		return
	}
	select {
	case g.Events <- RouterEvent{Tag: tag, Message: message}:
	default:
	}
}

// A2ARouter is the interface for A2A protocol route handling.
type A2ARouter interface {
	ServeAgentCard(w http.ResponseWriter, r *http.Request)
	ServeA2A(w http.ResponseWriter, r *http.Request)
	ServeAgentList(w http.ResponseWriter, r *http.Request)
}

type preflightEntry struct {
	ok        bool
	checkedAt time.Time
}

type RequestJob struct {
	Request  *http.Request
	Response chan *ProxyResponse
	Ctx      context.Context
	DBID     int64

	IsStream bool // Whether client expects SSE streaming
}

type ProxyResponse struct {
	Status int
	Body []byte
	Header http.Header
	Err error
	Stream io.ReadCloser
	ModelID string
	Provider string
	OriginalPayload map[string]interface{}
	Alternatives []engine.ModelCandidate
}

// writeSSEError sends an error message as a valid SSE event for streaming clients
func writeSSEError(w http.ResponseWriter, message string, modelID string) {
	id := fmt.Sprintf("chatcmpl-%d", time.Now().UnixNano())
	if modelID == "" {
		modelID = "error"
	}

	flusher, ok := w.(http.Flusher)

	// First send the error as a text delta so the user can see it
	errTextChunk, _ := json.Marshal(map[string]interface{}{
		"id":      id,
		"object":  "chat.completion.chunk",
		"created": time.Now().Unix(),
		"model":   modelID,
		"choices": []interface{}{
			map[string]interface{}{
				"index": 0,
				"delta": map[string]interface{}{
					"content": fmt.Sprintf("\n\n[FreeLLM Proxy Error: %s]\n\n", message),
				},
			},
		},
	})
	fmt.Fprintf(w, "data: %s\n\n", string(errTextChunk))

	// Then send the formal error object as a chunk
	errObjChunk, _ := json.Marshal(map[string]interface{}{
		"error": map[string]interface{}{
			"message": message,
			"type":    "server_error",
			"code":    "proxy_error",
		},
	})
	fmt.Fprintf(w, "data: %s\n\n", string(errObjChunk))

	// Finally send the finish reason and DONE sentinel
	stopChunk, _ := json.Marshal(map[string]interface{}{
		"id":      id,
		"object":  "chat.completion.chunk",
		"created": time.Now().Unix(),
		"model":   modelID,
		"choices": []interface{}{
			map[string]interface{}{
				"index":         0,
				"delta":         map[string]interface{}{},
				"finish_reason": "stop",
			},
		},
	})
	fmt.Fprintf(w, "data: %s\n\n", string(stopChunk))
	fmt.Fprintf(w, "data: [DONE]\n\n")
	if ok {
		flusher.Flush()
	}
}

func NewGateway(maxActive int, database *sql.DB, port int) *Gateway {
	g := &Gateway{
		Port: port,
		Queue: make(chan *RequestJob, 100),
		HighPriQueue: make(chan *RequestJob, 200),
		MaxActive: maxActive,
		DB: database,
		PrimaryCount: 10,
		Cache: make(map[string][]byte),
		providerCooldown: make(map[string]time.Time),
		Client: &http.Client{Timeout: 30 * time.Second},
		preflightCache: make(map[string]preflightEntry),
		Sessions:   NewSessionTracker(),
		activeSem: make(chan struct{}, maxActive),
		FanOutSize: 5,
		ShuffleEnabled: true,
		provenModels: make(map[string]bool),
		Events: make(chan RouterEvent, 512),
		ProviderURLs: make(map[string]string),
		}
	go g.workerLoop()
	return g
}

// SetProviderURL records a config-file override for one provider's
// completions endpoint. Empty url deletes the override.
func (g *Gateway) SetProviderURL(provider, url string) {
	if g == nil {
		return
	}
	g.providerMu.Lock()
	defer g.providerMu.Unlock()
	if g.ProviderURLs == nil {
		g.ProviderURLs = make(map[string]string)
	}
	if url == "" {
		delete(g.ProviderURLs, provider)
		return
	}
	g.ProviderURLs[provider] = url
}

// ConfigureRedis builds (or rebuilds) the Redis cache client. Empty addr
// closes any existing client and keeps the in-memory fallback.
func (g *Gateway) ConfigureRedis(addr, password string, db, poolSize, minIdle, dialTimeoutSec int) {
	if g == nil {
		return
	}
	if g.Redis != nil {
		_ = g.Redis.Close()
		g.Redis = nil
	}
	if addr == "" {
		return
	}
	if dialTimeoutSec <= 0 {
		dialTimeoutSec = 5
	}
	if poolSize <= 0 {
		poolSize = 10
	}
	if minIdle < 0 {
		minIdle = 0
	}
	g.Redis = redis.NewClient(&redis.Options{
		Addr:         addr,
		Password:     password,
		DB:           db,
		PoolSize:     poolSize,
		MinIdleConns: minIdle,
		DialTimeout:  time.Duration(dialTimeoutSec) * time.Second,
	})
}

// Drain waits for queued requests to clear, up to timeout, without closing
// the queues so a Quit can report rather than drop silently.
func (g *Gateway) Drain(timeout time.Duration) {
	if g == nil {
		return
	}
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if len(g.Queue) == 0 && len(g.HighPriQueue) == 0 {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	log.Printf("Gateway drain timed out with %d queued + %d priority jobs left", len(g.Queue), len(g.HighPriQueue))
}

func (g *Gateway) IsProven(modelID, provider string) bool {
	g.provenMu.RLock()
	defer g.provenMu.RUnlock()
	return g.provenModels[modelID+provider]
}

func (g *Gateway) MarkProven(modelID, provider string) {
	g.provenMu.Lock()
	defer g.provenMu.Unlock()
	if !g.provenModels[modelID+provider] {
		log.Printf("[ROUTER] Marking model %s(%s) as PROVEN - will receive extended timeouts", modelID, provider)
		g.provenModels[modelID+provider] = true
	}
}

func (g *Gateway) UpdateModels(models engine.RankedModels) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.RankedModels = models
}

func (g *Gateway) GetModels() engine.RankedModels {
	g.mu.RLock()
	defer g.mu.RUnlock()
	return g.RankedModels
}

func (g *Gateway) GetLastUsed() (string, string) {
	g.mu.RLock()
	defer g.mu.RUnlock()
	return g.LastUsedModel, g.LastUsedProvider
}

func (g *Gateway) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	authKey := os.Getenv("FREELLM_MASTER_KEY")
	if authKey != "" {
		token := r.Header.Get("Authorization")
		if token != "Bearer "+authKey {
			writeJSONError(w, 401, "Unauthorized", "invalid_api_key", "auth")
			return
		}
	}

	if r.URL.Path == "/health" || r.URL.Path == "/health/liveness" {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`{"status":"healthy"}`))
		return
	}
	if r.URL.Path == "/health/readiness" {
		g.mu.RLock()
		count := len(g.RankedModels)
		g.mu.RUnlock()
		if count > 0 {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			w.Write([]byte(`{"status":"ready"}`))
		} else {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusServiceUnavailable)
			w.Write([]byte(`{"status":"not_ready"}`))
		}
		return
	}
	if r.URL.Path == "/v1/models" || strings.HasPrefix(r.URL.Path, "/v1/models/") {
		g.handleModels(w, r)
		return
	}
	if r.URL.Path == "/v1/messages" {
		g.handleAnthropicMessages(w, r)
		return
	}
	if r.URL.Path == "/v1/responses" {
		g.handleResponsesAPI(w, r)
		return
	}
	// Session info endpoint
	if r.URL.Path == "/api/sessions" {
		g.mu.RLock()
		count := 0
		if g.Sessions != nil {
			count = g.Sessions.ActiveSessionCount()
		}
		g.mu.RUnlock()
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{
			"active_sessions": count,
		})
		return
	}

	// A2A protocol routes
	if g.A2A != nil {
		if r.URL.Path == "/.well-known/agent-card" {
			g.A2A.ServeAgentCard(w, r)
			return
		}
		if r.URL.Path == "/a2a" {
			g.A2A.ServeA2A(w, r)
			return
		}
		if r.URL.Path == "/a2a/agents" {
			g.A2A.ServeAgentList(w, r)
			return
		}

	}
	if r.URL.Path != "/v1/chat/completions" {
		http.NotFound(w, r)
		return
	}

	body, _ := io.ReadAll(r.Body)
	r.Body = io.NopCloser(bytes.NewBuffer(body))

	schema := gojsonschema.NewStringLoader(`{"type":"object","properties":{"model":{"type":"string"},"messages":{"type":"array"}},"required":["model","messages"]}`)
	result, err := gojsonschema.Validate(schema, gojsonschema.NewBytesLoader(body))
	if err == nil && !result.Valid() {
		writeJSONError(w, 400, "Invalid OpenAI Request Schema", "invalid_request_error", "request")
		return
	}

	ctx := r.Context()
	cacheKey := string(body)

	if g.Redis != nil {
		if val, err := g.Redis.Get(ctx, cacheKey).Bytes(); err == nil {
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("X-FreeLLM-Cache", "HIT (Redis)")
			w.Write(val)
			return
		}
	} else {
		g.cacheMu.RLock()
		if cached, ok := g.Cache[cacheKey]; ok {
			g.cacheMu.RUnlock()
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("X-FreeLLM-Cache", "HIT")
			w.Write(cached)
			return
		}
		g.cacheMu.RUnlock()
	}

	dbID := int64(0)
	if g.DB != nil {
		var headers strings.Builder
		for k, v := range r.Header {
			fmt.Fprintf(&headers, "%s: %s\n", k, strings.Join(v, ","))
		}
		dbID, _ = db.EnqueueRequest(g.DB, r.Method, r.URL.String(), headers.String(), body)
	}

	// Detect if client expects SSE streaming
	isStream := false
	var peekPayload map[string]interface{}
	if json.Unmarshal(body, &peekPayload) == nil {
		if s, ok := peekPayload["stream"].(bool); ok {
			isStream = s
		}
	}
	job := &RequestJob{Request: r, Response: make(chan *ProxyResponse, 1), Ctx: ctx, DBID: dbID, IsStream: isStream}
	// Process job with concurrency control: up to MaxActive concurrent
	// requests. When no slot is free, overflow to the bounded queue drained
	// by workerLoop instead of hanging; block only when the queue is full.
	select {
	case g.activeSem <- struct{}{}: // acquire slot
		go func() {
			defer func() { <-g.activeSem }() // release slot
			g.processJob(job)
		}()
	default:
		select {
		case g.Queue <- job:
		default:
			g.activeSem <- struct{}{} // acquire slot
			go func() {
				defer func() { <-g.activeSem }() // release slot
				g.processJob(job)
			}()
		}
	}

		wroteHeader := false
	// For streaming requests, send SSE headers IMMEDIATELY so the client
	// knows the connection is alive. This prevents "terminated" errors
	// from clients that timeout waiting for the initial response headers.
	if isStream {
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("Connection", "keep-alive")
		w.Header().Set("X-Accel-Buffering", "no")
		w.Header().Set("X-FreeLLM-Model", "routing")
		w.WriteHeader(http.StatusOK)
		wroteHeader = true
		if flusher, ok := w.(http.Flusher); ok {
			flusher.Flush()
		}
		log.Printf("[PROXY] Sent SSE headers immediately (stream=true)")
	}

	log.Printf("[PROXY] Waiting for job response (stream=%v)...", isStream)
	var resp *ProxyResponse
	// Keepalive loop: send periodic pings to prevent client timeouts
	keepaliveInterval := 10 * time.Second
	if isStream {
		keepaliveInterval = 5 * time.Second
	}
	keepaliveTicker := time.NewTicker(keepaliveInterval)
	defer keepaliveTicker.Stop()

WaitLoop:
	for {
		select {
		case resp = <-job.Response:
			break WaitLoop
		case <-keepaliveTicker.C:
			if isStream {
				// SSE headers already sent, just send keepalive comment
				fmt.Fprintf(w, ": keepalive\n\n")
				if flusher, ok := w.(http.Flusher); ok {
					flusher.Flush()
				}
				log.Printf("[PROXY] Sent SSE keepalive ping")
			} else {
				log.Printf("[PROXY] Still waiting for model response...")
			}
		case <-ctx.Done():
			log.Printf("[PROXY] Client disconnected while waiting")
			return
		}
	}
	log.Printf("[PROXY] Got response, err=%v status=%d", resp.Err, resp.Status)
	if resp.Err != nil {
		log.Printf("[PROXY] Job error: %v", resp.Err)
		if isStream {
			writeSSEError(w, resp.Err.Error(), "")
		} else {
			writeJSONError(w, http.StatusBadGateway, resp.Err.Error(), "server_error", "proxy")
		}
		return
	}

	if !wroteHeader {
		for k, v := range resp.Header {
			w.Header()[k] = v
		}
		// Add FreeLLM routing metadata so clients know which model/provider served them
		w.Header().Set("X-FreeLLM-Model", resp.ModelID)
		w.Header().Set("X-FreeLLM-Provider", resp.Provider)
		fullModelID := resp.ModelID + "(" + resp.Provider + ")"
		w.Header().Set("X-FreeLLM-FullModel", fullModelID)
		w.WriteHeader(resp.Status)
	} else {
		// Headers already sent (SSE keepalive), but add model info to trailers
		w.Header().Set("X-FreeLLM-Model", resp.ModelID)
		w.Header().Set("X-FreeLLM-Provider", resp.Provider)
	}

	if resp.Stream != nil {
		defer resp.Stream.Close()
		if flusher, ok := w.(http.Flusher); ok {
			g.streamSSE(w, flusher, resp.Stream, resp.ModelID, resp.Provider)
		} else {
			io.Copy(w, resp.Stream)
		}
		g.logUsage(resp.ModelID, nil, nil)
	} else if isStream {
		// If the response is not a stream but the client expects a stream (e.g. error or fallback/mock),
		// we must format it as SSE events.
		flusher, ok := w.(http.Flusher)

		var bodyMap map[string]interface{}
		isErrorBody := resp.Status >= 400
		hasErrorKey := false

		if json.Unmarshal(resp.Body, &bodyMap) == nil {
			if _, ok := bodyMap["error"]; ok {
				hasErrorKey = true
				isErrorBody = true
			}
		} else {
			// If not valid JSON, treat as error string
			isErrorBody = true
		}

		if isErrorBody && !hasErrorKey {
			// Extract a meaningful error message from JSON/non-JSON response
			errMsg := ""
			if bodyMap != nil {
				if msg, ok := bodyMap["message"].(string); ok && msg != "" {
					errMsg = msg
				} else if msg, ok := bodyMap["error_message"].(string); ok && msg != "" {
					errMsg = msg
				} else if msg, ok := bodyMap["msg"].(string); ok && msg != "" {
					errMsg = msg
				} else if msg, ok := bodyMap["detail"].(string); ok && msg != "" {
					errMsg = msg
				} else {
					// Convert bodyMap to a JSON string if possible, or fall back to raw body
					if rawJSON, err := json.Marshal(bodyMap); err == nil {
						errMsg = string(rawJSON)
					} else {
						errMsg = string(resp.Body)
					}
				}
			} else {
				errMsg = string(resp.Body)
			}

			// Wrap in standard OpenAI error format
			errJSON, _ := json.Marshal(map[string]interface{}{
				"error": map[string]interface{}{
					"message": errMsg,
					"type":    "server_error",
					"code":    "upstream_error",
				},
			})
			resp.Body = errJSON
		}

		modelID := resp.ModelID
		if modelID == "" {
			modelID = "error"
		}

		if isErrorBody {
			// Extract error message from resp.Body
			errMsg := "Unknown error"
			var errDetail map[string]interface{}
			if json.Unmarshal(resp.Body, &errDetail) == nil {
				if errSub, ok := errDetail["error"].(map[string]interface{}); ok {
					if msg, ok := errSub["message"].(string); ok {
						errMsg = msg
					}
				}
			}
			writeSSEError(w, errMsg, modelID)
			return
		} else {
			// It's a successful non-streaming response. Let's translate it into SSE chunks.
			id := fmt.Sprintf("chatcmpl-%d", time.Now().UnixNano())
			if customID, ok := bodyMap["id"].(string); ok && customID != "" {
				id = customID
			}
			
			content := ""
			finishReason := "stop"
			if choices, ok := bodyMap["choices"].([]interface{}); ok && len(choices) > 0 {
				if choice, ok := choices[0].(map[string]interface{}); ok {
					if msg, ok := choice["message"].(map[string]interface{}); ok {
						content, _ = msg["content"].(string)
					}
					if fr, ok := choice["finish_reason"].(string); ok && fr != "" {
						finishReason = fr
					}
				}
			}

			// Send text delta chunk
			if content != "" {
				chunk := map[string]interface{}{
					"id":      id,
					"object":  "chat.completion.chunk",
					"created": time.Now().Unix(),
					"model":   modelID,
					"choices": []interface{}{
						map[string]interface{}{
							"index": 0,
							"delta": map[string]interface{}{
								"role":    "assistant",
								"content": content,
							},
						},
					},
				}
				if cleaned, err := json.Marshal(chunk); err == nil {
					fmt.Fprintf(w, "data: %s\n\n", string(cleaned))
					if ok {
						flusher.Flush()
					}
				}
			}

			// Send final stop chunk
			stopChunk := map[string]interface{}{
				"id":      id,
				"object":  "chat.completion.chunk",
				"created": time.Now().Unix(),
				"model":   modelID,
				"choices": []interface{}{
					map[string]interface{}{
						"index":         0,
						"delta":         map[string]interface{}{},
						"finish_reason": finishReason,
					},
				},
			}
			if cleaned, err := json.Marshal(stopChunk); err == nil {
				fmt.Fprintf(w, "data: %s\n\n", string(cleaned))
			}
			fmt.Fprintf(w, "data: [DONE]\n\n")
			if ok {
				flusher.Flush()
			}
		}
	} else {
		// Rewrite model field to include provider for client visibility
		var respMap map[string]interface{}
		if json.Unmarshal(resp.Body, &respMap) == nil {
			if _, ok := respMap["model"]; ok {
				respMap["model"] = resp.ModelID + "(" + resp.Provider + ")"
				if rewritten, err := json.Marshal(respMap); err == nil {
					w.Write(rewritten)
					return
				}
			}
		}
		w.Write(resp.Body)
	}
}

// streamSSE reads an SSE stream from upstream, sanitizes each chunk,
// and forwards it to the client. It ensures proper [DONE] sentinel
// and finish_reason even if the upstream drops unexpectedly.
func (g *Gateway) streamSSE(w http.ResponseWriter, flusher http.Flusher, body io.ReadCloser, modelID string, provider string) {
	// Strip Content-Length since we may modify chunks
	w.Header().Del("Content-Length")

	bufReader := bufio.NewReader(body)
	sentFinishReason := false
	sentDone := false

	for {
		line, err := bufReader.ReadString('\n')
		if err != nil && line == "" {
			break
		}

		line = strings.TrimRight(line, "\r\n")

		if line == "" {
			// Empty lines are SSE field separators — forward them
			fmt.Fprintf(w, "\n")
			flusher.Flush()
			continue
		}

		if !strings.HasPrefix(line, "data: ") {
			// Non-data lines (e.g. comments) — forward as-is
			fmt.Fprintf(w, "%s\n", line)
			flusher.Flush()
			continue
		}

		data := line[6:]

		if data == "[DONE]" {
			sentDone = true
			fmt.Fprintf(w, "data: [DONE]\n\n")
			flusher.Flush()
			continue
		}

		// Parse the JSON chunk to sanitize it
		var chunk map[string]interface{}
		if json.Unmarshal([]byte(data), &chunk) != nil {
			// Not valid JSON — forward as-is
			fmt.Fprintf(w, "%s\n", line)
			flusher.Flush()
			continue
		}

		// Strip reasoning/reasoning_content from delta messages
		// Rewrite model field to include provider in every chunk
		if _, hasModel := chunk["model"]; hasModel {
			chunk["model"] = modelID + "(" + provider + ")"
		}

		if choices, ok := chunk["choices"].([]interface{}); ok {
			for _, c := range choices {
				if choice, ok := c.(map[string]interface{}); ok {
					if delta, ok := choice["delta"].(map[string]interface{}); ok {
							// Migrate reasoning_content to content if content is empty
						if rc, ok := delta["reasoning_content"].(string); ok && rc != "" {
							if existing, ok := delta["content"].(string); !ok || existing == "" {
								delta["content"] = rc
							}
						}
						if r, ok := delta["reasoning"].(string); ok && r != "" {
							if existing, ok := delta["content"].(string); !ok || existing == "" {
								delta["content"] = r
							}
						}
						delete(delta, "reasoning_content")
						delete(delta, "reasoning")
					}
					// Check if this chunk has a finish_reason
					if fr, ok := choice["finish_reason"]; ok && fr != nil && fr != "null" {
						frStr := fmt.Sprintf("%v", fr)
						if frStr != "" && frStr != "<nil>" {
							sentFinishReason = true
						}
					}
				}
			}
		}

		// Set model name in chunk
		// Re-serialize and forward
		cleaned, err := json.Marshal(chunk)
		if err != nil {
			fmt.Fprintf(w, "%s\n", line)
		} else {
			fmt.Fprintf(w, "data: %s\n", string(cleaned))
		}
		fmt.Fprintf(w, "\n")
		flusher.Flush()
	}

	// If the stream ended without [DONE] or without a finish_reason,
	// synthesize them so the client doesn't hang or error.
	if !sentFinishReason {
		id := fmt.Sprintf("chatcmpl-%d", time.Now().UnixNano())
		synthetic := map[string]interface{}{
			"id":      id,
			"object":  "chat.completion.chunk",
			"created": time.Now().Unix(),
			"model":   modelID,
			"choices": []interface{}{
				map[string]interface{}{
					"index":         0,
					"delta":         map[string]interface{}{},
					"finish_reason": "stop",
				},
			},
		}
		synthJSON, _ := json.Marshal(synthetic)
		fmt.Fprintf(w, "data: %s\n\n", string(synthJSON))
		flusher.Flush()
	}

	if !sentDone {
		fmt.Fprintf(w, "data: [DONE]\n\n")
		flusher.Flush()
	}
}

func (g *Gateway) workerLoop() {
	if g.MaxActive <= 0 {
		return
	}
	sem := make(chan struct{}, g.MaxActive)

	// Start 5 reserved high-priority workers that bypass the semaphore
	for i := 0; i < 5; i++ {
		go func() {
			for {
				job := <-g.HighPriQueue
				g.processJob(job)
			}
		}()
	}

	for {
		var job *RequestJob
		select {
		case job = <-g.HighPriQueue:
		default:
			select {
			case job = <-g.HighPriQueue:
			case job = <-g.Queue:
			}
		}
		sem <- struct{}{}
		go func(j *RequestJob) {
			defer func() { <-sem }()
			g.processJob(j)
		}(job)
	}
}

// processJob: GUARANTEED DELIVERY routing engine
// isTransientError returns true for HTTP status codes that are not the model's fault
func isTransientError(status int) bool {
	return status == 413 || status == 429 || status == 402 || status == 408 || status == 503
}


func (g *Gateway) onSuccess(job *RequestJob, model engine.ModelCandidate, proxyResp *ProxyResponse, body []byte) {
	log.Printf("[PROXY] Routed to: %s (%s) score=%.1f", model.ID, model.Provider, model.Score)
	g.mu.Lock()
	g.LastUsedModel = model.ID
	g.LastUsedProvider = model.Provider
	g.mu.Unlock()
	if job.DBID > 0 {
		db.DequeueRequest(g.DB, job.DBID)
	}
	if g.DB != nil {
		db.RecordSuccess(g.DB, model.ID)
	}
	g.logUsage(model.ID, body, proxyResp.Body)
	if proxyResp.Stream == nil {
		if g.Redis != nil {
			g.Redis.Set(job.Ctx, string(body), proxyResp.Body, 1*time.Hour)
		} else {
			g.cacheMu.Lock()
			g.Cache[string(body)] = proxyResp.Body
			g.cacheMu.Unlock()
		}
	}
	// Set model/provider metadata on the response so ServeHTTP can expose them
	proxyResp.ModelID = model.ID
	proxyResp.Provider = model.Provider
	job.Response <- proxyResp
}

// classifyRequest detects tool-call requests and splits models by tool compatibility
func (g *Gateway) classifyRequest(body []byte, models []engine.ModelCandidate) (hasTools bool, toolModels []engine.ModelCandidate, plainModels []engine.ModelCandidate) {
	var payload map[string]interface{}
	if err := json.Unmarshal(body, &payload); err != nil {
		return false, nil, nil
	}
			if _, ok := payload["tools"]; ok {
		hasTools = true
	}
	if tc, ok := payload["tool_choice"]; ok && tc != nil && tc != "none" {
		hasTools = true
	}
	if msgs, ok := payload["messages"].([]interface{}); ok {
		for _, msg := range msgs {
			if m, ok := msg.(map[string]interface{}); ok {
				if r, ok := m["role"].(string); ok && r == "tool" {
					hasTools = true
				}
				if _, ok := m["tool_calls"]; ok {
					hasTools = true
				}
			}
		}
	}

	log.Printf("[ROUTER] classifyRequest: hasTools=%v", hasTools)
	noTool := map[string]bool{
		"cloudflare": true,
		"deepinfra":  true,
	}
	for _, m := range models {
		if noTool[m.Provider] {
			plainModels = append(plainModels, m)
		} else {
			toolModels = append(toolModels, m)
		}
	}
	return
}

// filterCandidates removes circuit-broken models
func (g *Gateway) filterCandidates(all engine.RankedModels) []engine.ModelCandidate {
	skipProvider := map[string]bool{"ollama": true, "lm_studio": true}
	valid := make([]engine.ModelCandidate, 0, len(all))
	skipped := 0
	// Check provider cooldowns
	g.cooldownMu.Lock()
	now := time.Now()
	activeCooldowns := make(map[string]bool)
	for prov, until := range g.providerCooldown {
		if now.Before(until) {
			activeCooldowns[prov] = true
		} else {
			delete(g.providerCooldown, prov)
		}
	}
	g.cooldownMu.Unlock()

	// Apply score floor: models with large parameters should never have negative scores
	// This prevents benchmark failures (429/timeout) from permanently sinking good models
	for i := range all {
		if all[i].Score < 0 && all[i].Parameters > 0 {
			minScore := (float64(min(all[i].Parameters, 405)) / 100.0) * 0.2
			all[i].Score = minScore
		}
	}

	for _, m := range all {
		if m.Score < 0 {
			skipped++
			continue
		}
		if skipProvider[m.Provider] {
			skipped++
			continue
		}
		if activeCooldowns[m.Provider] {
			skipped++
			continue
		}
		if g.getAPIKey(m.Provider) == "" {
			skipped++
			continue
		}
		if g.DB != nil {
			blocked, _ := db.GetCircuitBreakerList(g.DB)
			if blocked[m.ID] || blocked[m.Provider+"/"+m.ID] {
				skipped++
				continue
			}
		}
		valid = append(valid, m)
	}
	nvidiaCount := 0
	for _, m := range all {
		if m.Provider == "nvidia" || m.Provider == "nvidia_nim" {
			nvidiaCount++
		}
	}
	log.Printf("[ROUTER] filterCandidates: %d/%d valid (skipped %d, nvidiaInAll=%d)", len(valid), len(all), skipped, nvidiaCount)
	if len(valid) > 0 {
		top3 := make([]string, 0, 3)
		for i := 0; i < 3 && i < len(valid); i++ {
			top3 = append(top3, valid[i].ID+"("+valid[i].Provider+")="+fmt.Sprintf("%.1f", valid[i].Score))
		}
		log.Printf("[ROUTER] filterCandidates top3: %v", top3)
	}
	return valid
}

// autoRecoverCircuitBreakers resets all circuit-broken models for a second chance
func (g *Gateway) autoRecoverCircuitBreakers() {
	g.cbRecoveryMu.Lock()
	defer g.cbRecoveryMu.Unlock()

	// Clear in-memory provider cooldowns
	g.cooldownMu.Lock()
	g.providerCooldown = make(map[string]time.Time)
	g.cooldownMu.Unlock()

	if g.DB != nil {
		g.DB.Exec("UPDATE model_history SET failure_count = 0, retry_after = NULL WHERE failure_count >= 3")
	}
	log.Println("[ROUTER] Circuit breakers and provider cooldowns auto-recovered")
}

// sanitizeRequestBody cleans request body for provider compatibility:
// - ALWAYS strips reasoning_content from messages (DeepSeek adds this, breaks other providers)
// - ALWAYS strips unsupported params per provider
// - For no-tool providers: strips tools/tool_choice/tool messages/tool_calls
// - Sets null assistant content to ""
// isReasoningModel detects models that produce reasoning/thinking tokens.
// These models split max_tokens between thinking and content, so low limits
// cause empty responses (all tokens consumed by thinking).
func isReasoningModel(modelID string) bool {
	lower := strings.ToLower(modelID)
	// DeepSeek R1 and V3+ produce reasoning tokens
	if strings.Contains(lower, "deepseek-r") || strings.Contains(lower, "deepseek-v") || strings.Contains(lower, "deepseek-v4") {
		return true
	}
	// OpenAI o-series reasoning models
	if strings.Contains(lower, "/o1-") || strings.Contains(lower, "/o3-") || strings.Contains(lower, "/o4-") {
		return true
	}
	if strings.HasPrefix(lower, "o1-") || strings.HasPrefix(lower, "o3-") || strings.HasPrefix(lower, "o4-") {
		return true
	}
	// Other known reasoning models
	if strings.Contains(lower, "reason") || strings.Contains(lower, "thinking") {
		return true
	}
	return false
}

// - Sets default max_tokens if not provided
func (g *Gateway) sanitizeRequestBody(provider string, body []byte, hasTools bool, resolvedModelID string) []byte {
	noTool := map[string]bool{
		"cloudflare": true,
		"deepinfra":  true,
	}
	var payload map[string]interface{}
	if err := json.Unmarshal(body, &payload); err != nil {
		return body
	}

	// Clean messages: strip reasoning_content, fix null content, handle tool fields
	if msgs, ok := payload["messages"].([]interface{}); ok {
		var clean []interface{}
		for _, msg := range msgs {
			m, ok := msg.(map[string]interface{})
			if !ok {
				clean = append(clean, msg)
				continue
			}
			// ALWAYS strip reasoning_content - DeepSeek models add this and
			// other providers reject it with "Extra inputs are not permitted"
			// Migrate reasoning to content if content is empty
			if rc, ok := m["reasoning_content"].(string); ok && rc != "" {
				if existing, ok := m["content"].(string); !ok || existing == "" {
					m["content"] = rc
				}
			}
			if r, ok := m["reasoning"].(string); ok && r != "" {
				if existing, ok := m["content"].(string); !ok || existing == "" {
					m["content"] = r
				}
			}
			delete(m, "reasoning_content")
			delete(m, "reasoning")

			// Fix null assistant content -> ""
			if r, ok := m["role"].(string); ok && r == "assistant" {
				if content, exists := m["content"]; exists && content == nil {
					m["content"] = ""
				}
			}

			// For no-tool providers: strip tool-related fields
			if noTool[provider] && hasTools {
				if r, ok := m["role"].(string); ok && r == "tool" {
					continue // skip tool result messages entirely
				}
				delete(m, "tool_calls")
				delete(m, "tool_call_id")
			}
			clean = append(clean, m)
		}
		payload["messages"] = clean

		// Ensure last message is from user - many providers reject
		// requests where the last message is role=assistant
		if len(clean) > 0 {
			if last, ok := clean[len(clean)-1].(map[string]interface{}); ok {
				if r, ok := last["role"].(string); ok && r == "assistant" {
					// Append a continuation prompt so the provider accepts the request
					clean = append(clean, map[string]interface{}{
						"role":    "user",
						"content": "continue",
					})
					payload["messages"] = clean
				}
			}
		}
	}

	// For no-tool providers: strip tools and tool_choice
	if noTool[provider] && hasTools {
		delete(payload, "tools")
		delete(payload, "tool_choice")
	}

	// Strip unsupported params per provider
	switch provider {
	case "mistral", "codestral":
		delete(payload, "frequency_penalty")
		delete(payload, "presence_penalty")
	case "nvidia", "nvidia_nim", "cerebras":
		delete(payload, "frequency_penalty")
		delete(payload, "presence_penalty")
		delete(payload, "logit_bias")
		delete(payload, "logprobs")
		delete(payload, "top_logprobs")
	case "cohere":
		delete(payload, "logit_bias")
		delete(payload, "logprobs")
	case "groq":
		delete(payload, "logit_bias")
		delete(payload, "logprobs")
		delete(payload, "top_logprobs")
	}

	// Smart max_tokens handling for reasoning vs non-reasoning models
	// Use the resolved model ID (e.g. "deepseek-v4-flash-free") not the alias ("free-llm")
	isReasoning := isReasoningModel(resolvedModelID)
	if mt, ok := payload["max_tokens"]; ok {
		// User provided max_tokens - check if it's too low for reasoning models
		if isReasoning {
			if mtFloat, ok := mt.(float64); ok && mtFloat < 2048 {
				// Reasoning models split tokens between thinking and content.
				// Low max_tokens causes all tokens to be spent on thinking,
				// leaving 0 for content. Boost to safe minimum.
				delete(payload, "max_tokens")
			}
		}
	} else {
		// No max_tokens provided - set a generous default
		if isReasoning {
			// Reasoning models need headroom for thinking + content
			payload["max_tokens"] = 8192
		} else {
			payload["max_tokens"] = 4096
		}
	}

	if out, err := json.Marshal(payload); err == nil {
		return out
	}
	return body
}

// PreFlightCheck with 5-minute cache
func (g *Gateway) PreFlightCheck(model engine.ModelCandidate) bool {
	targetURL := g.getProviderURL(model.ID, model.Provider)
	if targetURL == "" {
		return false
	}
	parsed, err := url.Parse(targetURL)
	if err != nil {
		return false
	}
	host := parsed.Host

	g.preflightCacheMu.RLock()
	if e, ok := g.preflightCache[host]; ok && time.Since(e.checkedAt) < 5*time.Minute {
		g.preflightCacheMu.RUnlock()
		return e.ok
	}
	g.preflightCacheMu.RUnlock()

	client := &http.Client{Timeout: 3 * time.Second}
	resp, err := client.Head(parsed.Scheme + "://" + host)
	ok := err == nil
	if ok {
		resp.Body.Close()
	}
	g.preflightCacheMu.Lock()
	g.preflightCache[host] = preflightEntry{ok: ok, checkedAt: time.Now()}
	g.preflightCacheMu.Unlock()
	return ok
}

// forwardRequest sends the request to a specific provider
func (g *Gateway) forwardRequest(client *http.Client, r *http.Request, model engine.ModelCandidate, body []byte) *ProxyResponse {
	// Fetch fallback alternatives from RankedModels
	g.mu.RLock()
	allModels := g.RankedModels
	g.mu.RUnlock()

	candidates := g.filterCandidates(allModels)
	var alternatives []engine.ModelCandidate
	for _, c := range candidates {
		if c.ID != model.ID || c.Provider != model.Provider {
			alternatives = append(alternatives, c)
		}
	}

	return g.forwardRequestInternal(client, r, model, body, false, alternatives)
}

func (g *Gateway) forwardRequestInternal(client *http.Client, r *http.Request, model engine.ModelCandidate, body []byte, isContinuation bool, alternatives []engine.ModelCandidate) *ProxyResponse {
	trimmedBody := strings.TrimSpace(string(body))
	if len(trimmedBody) == 0 || (trimmedBody[0] != '{' && trimmedBody[0] != '[') {
		return &ProxyResponse{Err: fmt.Errorf("invalid request body: must be JSON object or array")}
	}

	var payload map[string]interface{}
	if err := json.Unmarshal(body, &payload); err != nil {
		return &ProxyResponse{Err: fmt.Errorf("unmarshal request: %v", err)}
	}

	// Set model ID, stripping provider prefixes where needed
	modelForAPI := model.ID
	if model.Provider == "nvidia_nim" {
		modelForAPI = strings.TrimPrefix(modelForAPI, "nvidia_nim/")
	}
	payload["model"] = modelForAPI

	stream, _ := payload["stream"].(bool)
	newBody, _ := json.Marshal(payload)
	if mapped, err := TransformRequestBody(model.Provider, newBody); err == nil {
		newBody = mapped
	}

	targetURL := g.getProviderURL(model.ID, model.Provider)
	if targetURL == "" {
		return &ProxyResponse{Err: fmt.Errorf("unsupported provider: %s", model.Provider)}
	}

	req, err := http.NewRequestWithContext(r.Context(), "POST", targetURL, bytes.NewBuffer(newBody))
	if err != nil {
		return &ProxyResponse{Err: err}
	}
	g.transformRequest(req, model.Provider)

	resp, err := client.Do(req)
	if err != nil {
		return &ProxyResponse{Err: fmt.Errorf("%s: %v", model.Provider, err)}
	}

	isHTML := strings.Contains(strings.ToLower(resp.Header.Get("Content-Type")), "text/html")
	if isHTML {
		defer resp.Body.Close()
		return &ProxyResponse{
			Status: http.StatusNotAcceptable,
			Err:    fmt.Errorf("%s: provider returned HTML instead of API response", model.Provider),
		}
	}

	if stream && resp.StatusCode == http.StatusOK {
		var streamBody io.ReadCloser = resp.Body
		if !isContinuation {
			streamBody = g.newContinuationStream(client, r, model, body, resp.Body, alternatives)
		}

		var payload map[string]interface{}
		json.Unmarshal(body, &payload)

		return &ProxyResponse{
			Status:          resp.StatusCode,
			Header:          resp.Header,
			Stream:          streamBody,
			ModelID:         model.ID,
			Provider:        model.Provider,
			OriginalPayload: payload,
			Alternatives:    alternatives,
		}
	}

	defer resp.Body.Close()

	respBody, _ := io.ReadAll(resp.Body)

	if !stream && resp.StatusCode == 200 {
		if mapped, err := TransformResponseBody(model.Provider, respBody); err == nil {
			respBody = mapped
		}
		var rd map[string]interface{}
		if json.Unmarshal(respBody, &rd) == nil {
			// Strip reasoning_content from response messages too
			if choices, ok := rd["choices"].([]interface{}); ok {
				for _, c := range choices {
					if choice, ok := c.(map[string]interface{}); ok {
						if msg, ok := choice["message"].(map[string]interface{}); ok {
							// Migrate reasoning to content if content is empty
							if rc, ok := msg["reasoning_content"].(string); ok && rc != "" {
								if existing, ok := msg["content"].(string); !ok || existing == "" {
									msg["content"] = rc
								}
							}
							if r, ok := msg["reasoning"].(string); ok && r != "" {
								if existing, ok := msg["content"].(string); !ok || existing == "" {
									msg["content"] = r
								}
							}
							delete(msg, "reasoning_content")
							delete(msg, "reasoning")
						}
					}
				}
				rd["choices"] = choices
			}
			// Add usage if missing
			if _, ok := rd["usage"]; !ok {
				rd["usage"] = map[string]int{
					"prompt_tokens":     len(body) / 4,
					"completion_tokens": len(respBody) / 4,
					"total_tokens":      (len(body) + len(respBody)) / 4,
				}
			}
			// Set model name in response
			rd["model"] = model.ID

			respBody, _ = json.Marshal(rd)
		}
	}

	// Strip Content-Length when we modify the response body (reasoning_content stripping, usage injection)
	if !stream && resp.StatusCode == 200 {
		resp.Header.Del("Content-Length")
	}

	if !stream && resp.StatusCode == 200 && !isContinuation {
		// Transform plaintext tool calls into formal tool_calls
		respBody = g.transformPlaintextToolCalls(respBody)

		// Prepend initial model prefix (prependModelPrefixNonStream will check if response has tool calls)
		respBody = g.prependModelPrefixNonStream(respBody, model)

		if g.isResponseTruncated(respBody) {
			log.Printf("[AUTO-CONTINUE] Non-stream response truncated, starting auto-continuation...")
			respBody = g.autoContinueNonStream(client, r, model, body, respBody, alternatives)
		}
	}

	var payload_final map[string]interface{}
	json.Unmarshal(body, &payload_final)

	return &ProxyResponse{
		Status:          resp.StatusCode,
		Body:            respBody,
		Header:          resp.Header,
		ModelID:         model.ID,
		Provider:        model.Provider,
		OriginalPayload: payload_final,
		Alternatives:    alternatives,
	}
}

// prependModelPrefixNonStream prepends [Model: id | Provider: provider] to the assistant message
func (g *Gateway) prependModelPrefixNonStream(respBody []byte, model engine.ModelCandidate) []byte {
	var resp map[string]interface{}
	if err := json.Unmarshal(respBody, &resp); err != nil {
		return respBody
	}
	choices, ok := resp["choices"].([]interface{})
	if !ok || len(choices) == 0 {
		return respBody
	}
	choice, ok := choices[0].(map[string]interface{})
	if !ok {
		return respBody
	}
	msg, ok := choice["message"].(map[string]interface{})
	if !ok {
		return respBody
	}

	// Inject prefix (always, as requested)
	content, _ := msg["content"].(string)
	prefix := fmt.Sprintf("[Model: %s | Provider: %s]\n\n", model.ID, model.Provider)
	msg["content"] = prefix + content

	if merged, err := json.Marshal(resp); err == nil {
		return merged
	}
	return respBody
}

// isResponseTruncated checks if a response was cut off (no proper completion)
func (g *Gateway) isResponseTruncated(respBody []byte) bool {
	var resp map[string]interface{}
	if err := json.Unmarshal(respBody, &resp); err != nil {
		return false // Can't parse, assume not truncated
	}
	choices, ok := resp["choices"].([]interface{})
	if !ok || len(choices) == 0 {
		return false
	}
	choice, ok := choices[0].(map[string]interface{})
	if !ok {
		return false
	}

	// Check if this is a tool call response
	if msg, ok := choice["message"].(map[string]interface{}); ok {
		if _, hasToolCalls := msg["tool_calls"]; hasToolCalls {
			return false // Don't auto-continue tool calls
		}
	}

	// Check finish_reason
	if fr, ok := choice["finish_reason"]; ok && fr != nil {
		frStr := fmt.Sprintf("%v", fr)
		if frStr == "" || frStr == "<nil>" || frStr == "null" {
			// No finish_reason - treat as truncated
			return true
		}
		// Definite completions
		if frStr == "stop" || frStr == "end_turn" || frStr == "tool_calls" || frStr == "function_call" {
			return false
		}
		// Any other finish_reason (like "length", "max_tokens", etc.) - treat as truncated
		return true
	}
	// No finish_reason field at all - treat as truncated
	return true
}

// autoContinueNonStream continues a truncated response by sending a follow-up request
func (g *Gateway) autoContinueNonStream(client *http.Client, r *http.Request, initialModel engine.ModelCandidate, originalBody []byte, firstRespBody []byte, alternatives []engine.ModelCandidate) []byte {
	currentRespBody := firstRespBody
	var accumulatedContent strings.Builder

	// Parse first response content
	var resp map[string]interface{}
	if err := json.Unmarshal(firstRespBody, &resp); err != nil {
		return firstRespBody
	}
	choices, ok := resp["choices"].([]interface{})
	if !ok || len(choices) == 0 {
		return firstRespBody
	}
	choice, ok := choices[0].(map[string]interface{})
	if !ok {
		return firstRespBody
	}
	msg, ok := choice["message"].(map[string]interface{})
	if !ok {
		return firstRespBody
	}
	content, _ := msg["content"].(string)
	accumulatedContent.WriteString(content)

	// Keep track of the request payload we are building
	var currentPayload map[string]interface{}
	if err := json.Unmarshal(originalBody, &currentPayload); err != nil {
		return firstRespBody
	}

	currentModel := initialModel
	fallbackIdx := 0

	for i := 0; i < 5; i++ { // limit to 5 continuations to avoid infinite loop
		// Get original messages
		originalMsgs, ok := currentPayload["messages"].([]interface{})
		if !ok {
			break
		}

		// Build new messages: original messages + the accumulated assistant response so far + "continue" user message
		newMsgs := make([]interface{}, len(originalMsgs))
		copy(newMsgs, originalMsgs)
		newMsgs = append(newMsgs, map[string]interface{}{
			"role":    "assistant",
			"content": accumulatedContent.String(),
		})
		newMsgs = append(newMsgs, map[string]interface{}{
			"role":    "user",
			"content": "continue",
		})

		newPayload := make(map[string]interface{})
		for k, v := range currentPayload {
			newPayload[k] = v
		}
		newPayload["messages"] = newMsgs

		// Ensure max_tokens is set high enough for continuation
		newPayload["max_tokens"] = 8192

		newBody, err := json.Marshal(newPayload)
		if err != nil {
			break
		}

		log.Printf("[AUTO-CONTINUE] Sending non-stream continuation attempt %d for model %s", i+1, currentModel.ID)

		// Make the request using forwardRequestInternal with isContinuation = true
		contResp := g.forwardRequestInternal(client, r, currentModel, newBody, true, nil)

		// Fallback switching if the continuation fails
		for (contResp.Err != nil || contResp.Status != 200) && fallbackIdx < len(alternatives) {
			fallbackModel := alternatives[fallbackIdx]
			fallbackIdx++
			log.Printf("[AUTO-CONTINUE] Model %s failed in continuation, switching to fallback %s...", currentModel.ID, fallbackModel.ID)

			contResp = g.forwardRequestInternal(client, r, fallbackModel, newBody, true, nil)
			if contResp.Err == nil && contResp.Status == 200 {
				currentModel = fallbackModel
				accumulatedContent.WriteString(fmt.Sprintf("\n\n[Switched to Model: %s | Provider: %s due to error/cutoff]\n\n", currentModel.ID, currentModel.Provider))
				break
			}
		}

		if contResp.Err != nil || contResp.Status != 200 {
			log.Printf("[AUTO-CONTINUE] Continuation attempt %d failed completely.", i+1)
			errMsg := "[FreeLLM Proxy Error: Continuation failed. Response may be incomplete.]"
			if contResp.Err != nil {
				errMsg = fmt.Sprintf("[FreeLLM Proxy Error: Continuation failed: %v]", contResp.Err)
			}
			accumulatedContent.WriteString("\n\n" + errMsg + "\n\n")
			
			// Update the original choice's message content with what we have
			msg["content"] = accumulatedContent.String()
			if merged, err := json.Marshal(resp); err == nil {
				currentRespBody = merged
			}
			break
		}

		var contRespMap map[string]interface{}
		if err := json.Unmarshal(contResp.Body, &contRespMap); err != nil {
			break
		}
		contChoices, ok := contRespMap["choices"].([]interface{})
		if !ok || len(contChoices) == 0 {
			break
		}
		contChoice, ok := contChoices[0].(map[string]interface{})
		if !ok {
			break
		}
		contMsg, ok := contChoice["message"].(map[string]interface{})
		if !ok {
			break
		}
		contContent, _ := contMsg["content"].(string)
		if contContent == "" {
			log.Printf("[AUTO-CONTINUE] Continuation returned empty content, stopping.")
			break
		}

		// Inject continuation marker
		accumulatedContent.WriteString(fmt.Sprintf("\n\n[Continued with Model: %s | Provider: %s]\n\n", currentModel.ID, currentModel.Provider))
		accumulatedContent.WriteString(contContent)

		// Update finish_reason from the continuation
		newFinishReason := ""
		if fr, ok := contChoice["finish_reason"]; ok && fr != nil {
			newFinishReason = fmt.Sprintf("%v", fr)
		}

		// Update the original choice's message content and finish_reason
		msg["content"] = accumulatedContent.String()
		choice["finish_reason"] = contChoice["finish_reason"]

		// Re-serialize the response
		if merged, err := json.Marshal(resp); err == nil {
			currentRespBody = merged
		}

		// Check if we need to continue again
		if !g.isResponseTruncated(contResp.Body) {
			log.Printf("[AUTO-CONTINUE] Continuation complete with finish_reason: %s", newFinishReason)
			break
		}
	}

	return currentRespBody
}

type continuationStream struct {
	g                 *Gateway
	client            *http.Client
	req               *http.Request
	model             engine.ModelCandidate
	alternatives      []engine.ModelCandidate
	fallbackIdx       int
	originalBody      []byte
	currentStream     io.ReadCloser
	reader            *bufio.Reader
	accumulatedText   strings.Builder
	finishReason      string
	eofReached        bool
	err               error
	buffer            bytes.Buffer
	continuationCount int
	firstChunkParsed  bool
	prefixSent        bool
	isToolCall        bool
	finishReasonSent  bool
	lastAccumulatedLen int
}

func (g *Gateway) newContinuationStream(client *http.Client, r *http.Request, model engine.ModelCandidate, originalBody []byte, firstStream io.ReadCloser, alternatives []engine.ModelCandidate) *continuationStream {
	return &continuationStream{
		g:             g,
		client:        client,
		req:           r,
		model:         model,
		alternatives:  alternatives,
		originalBody:  originalBody,
		currentStream: firstStream,
		reader:        bufio.NewReader(firstStream),
		lastAccumulatedLen: 0,
	}
}

func (s *continuationStream) injectTextChunk(text string) {
	id := fmt.Sprintf("chatcmpl-%d", time.Now().UnixNano())
	chunk := map[string]interface{}{
		"id":      id,
		"object":  "chat.completion.chunk",
		"created": time.Now().Unix(),
		"model":   s.model.ID,
		"choices": []interface{}{
			map[string]interface{}{
				"index": 0,
				"delta": map[string]interface{}{
					"content": text,
				},
			},
		},
	}
	if cleaned, err := json.Marshal(chunk); err == nil {
		s.buffer.WriteString("data: " + string(cleaned) + "\n\n")
	}
}

func (s *continuationStream) injectFinishReasonChunk(fr string) {
	id := fmt.Sprintf("chatcmpl-%d", time.Now().UnixNano())
	chunk := map[string]interface{}{
		"id":      id,
		"object":  "chat.completion.chunk",
		"created": time.Now().Unix(),
		"model":   s.model.ID,
		"choices": []interface{}{
			map[string]interface{}{
				"index":         0,
				"delta":         map[string]interface{}{},
				"finish_reason": fr,
			},
		},
	}
	if cleaned, err := json.Marshal(chunk); err == nil {
		s.buffer.WriteString("data: " + string(cleaned) + "\n\n")
	}
}

func (s *continuationStream) Read(p []byte) (int, error) {
	// If there are bytes in the buffer, read them first
	if s.buffer.Len() > 0 {
		return s.buffer.Read(p)
	}

	if s.eofReached {
		if s.err != nil {
			return 0, s.err
		}
		return 0, io.EOF
	}

	// Read lines from the current stream until we can fill the buffer or hit EOF
	for s.buffer.Len() == 0 {
		// Mandatory prefix injection if not yet sent (as requested by user)
		if !s.prefixSent && !s.isToolCall {
			s.injectTextChunk(fmt.Sprintf("[Model: %s | Provider: %s]\n\n", s.model.ID, s.model.Provider))
			s.prefixSent = true
			// After injecting prefix, we must return it immediately to avoid delays
			return s.buffer.Read(p)
		}

		type result struct {
			line string
			err  error
		}
		resCh := make(chan result, 1)

		go func() {
			line, err := s.reader.ReadString('\n')
			resCh <- result{line, err}
		}()

		var line string
		var err error
		
		watchdogTimeout := 60 * time.Second
		if !s.firstChunkParsed {
			watchdogTimeout = 120 * time.Second // Lenient for first token (reasoning models)
		} else if s.g.IsProven(s.model.ID, s.model.Provider) {
			watchdogTimeout = 300 * time.Second
		}

		select {
		case res := <-resCh:
			line = res.line
			err = res.err
		case <-time.After(watchdogTimeout):
			log.Printf("[WATCHDOG] Stream stall detected for %s(%s) after %v, closing connection", s.model.ID, s.model.Provider, watchdogTimeout)
			s.currentStream.Close()
			err = fmt.Errorf("stream stalled")
		case <-s.req.Context().Done():
			// Client disconnected - STOP EVERYTHING
			err = s.req.Context().Err()
			s.currentStream.Close()
			s.eofReached = true
			s.err = err
			return 0, err
		}

		trimmed := strings.TrimRight(line, "\r\n")
		if trimmed != "" {
			log.Printf("[STREAM-RAW] %s", trimmed)
			if strings.HasPrefix(trimmed, "data: ") {
				data := trimmed[6:]
				if data != "[DONE]" {
					var chunk map[string]interface{}
					if err := json.Unmarshal([]byte(data), &chunk); err == nil {
						s.firstChunkParsed = true
						if choices, ok := chunk["choices"].([]interface{}); ok && len(choices) > 0 {
							if choice, ok := choices[0].(map[string]interface{}); ok {
								if fr, ok := choice["finish_reason"].(string); ok && fr != "" {
									s.finishReason = fr
									s.finishReasonSent = true
								}
								if delta, ok := choice["delta"].(map[string]interface{}); ok {
									if content, ok := delta["content"].(string); ok {
										s.accumulatedText.WriteString(content)
									}
									if rc, ok := delta["reasoning_content"].(string); ok {
										s.accumulatedText.WriteString(rc)
									}
									if r, ok := delta["reasoning"].(string); ok {
										s.accumulatedText.WriteString(r)
									}
									if _, ok := delta["tool_calls"]; ok {
										s.isToolCall = true
									}
								}
							}
						}
					}
				}
				s.buffer.WriteString(line)
			} else {
				// Pass through comments/etc, but detect JSON errors
				lineTrimmed := strings.TrimSpace(trimmed)
				if lineTrimmed != "" {
					// Detect JSON error even if we have some text already
					isError := (strings.Contains(lineTrimmed, "\"error\"") || 
						strings.Contains(lineTrimmed, "\"success\":false") || 
						strings.Contains(lineTrimmed, "\"code\":")) && 
						strings.Contains(lineTrimmed, "{")
					
					if isError || (s.accumulatedText.Len() == 0 && (strings.Contains(lineTrimmed, "Authorization") || strings.Contains(lineTrimmed, "auth"))) {
						log.Printf("[STREAM-ERROR] Provider %s sent invalid SSE line (likely JSON error): %s", s.model.Provider, lineTrimmed)
						// Force demotion of this model
						s.g.DemoteModel(s.model.ID)
						
						// If it looks like an auth error, cooldown the whole provider
						if strings.Contains(lineTrimmed, "Authorization") || strings.Contains(lineTrimmed, "auth") || strings.Contains(lineTrimmed, "key") {
							s.g.recordProviderAuthFail(s.model.Provider)
						}
						
						// Terminate this stream immediately and trigger retry
						s.currentStream.Close()
						err = fmt.Errorf("provider error: %s", lineTrimmed)
						break
					}
				}
				s.buffer.WriteString(line)
			}
		} else if line != "" {
			// This was just a newline, but keep reading until we have a chunk or EOF
		}

		if err != nil {
			// Current stream ended or failed
			s.currentStream.Close()
			log.Printf("[STREAM-END] Stream from %s(%s) ended with: %v (accumulated=%d chars)", s.model.ID, s.model.Provider, err, s.accumulatedText.Len())

			// ── Empty or Failed Tool Call Retry (Multi-Batch) ─────────────
			// Only treat tool call as failed if the stream crashed (err != io.EOF) or finishReason is a truncation reason like length.
			// Clean EOF terminations (err == io.EOF) with tool calls should be treated as successful tool calls.
			isFailedToolCall := s.isToolCall && err != io.EOF && s.finishReason != "tool_calls" && s.finishReason != "stop" && s.finishReason != ""
			if ((s.accumulatedText.Len() == 0 && !s.isToolCall) || isFailedToolCall) && s.continuationCount < 20 {
				log.Printf("[AUTO-CONTINUE] Stream from %s(%s) failed (empty=%v, tool_fail=%v), demoting and trying global fan-out...", 
					s.model.ID, s.model.Provider, s.accumulatedText.Len() == 0, isFailedToolCall)
				
				// Demote the model that gave us nothing
				s.g.DemoteModel(s.model.ID)

				// Try up to 10 batches of 10 models each (total 100 potential models)
				success := false
				allModels := s.g.GetModels()
				validModels := s.g.filterCandidates(allModels)
				
				for batch := 0; batch < 5; batch++ {
					fanOutSize := s.g.FanOutSize
					if fanOutSize < 3 {
						fanOutSize = 3
					}
					if fanOutSize > 50 {
						fanOutSize = 50 // Cap global search to avoid local system exhaust
					}
					
					var fanModels []engine.ModelCandidate
					indices := rand.Perm(len(validModels))
					for _, idx := range indices {
						candidate := validModels[idx]
						// Skip models we've already tried if possible, or just skip current failing one
						if candidate.ID == s.model.ID && candidate.Provider == s.model.Provider {
							continue
						}
						
						fanModels = append(fanModels, candidate)
						if len(fanModels) >= fanOutSize {
							break
						}
					}
					
					if len(fanModels) == 0 {
						break
					}

					log.Printf("[AUTO-CONTINUE] Batch %d: Global random fan-out with %d models...", batch+1, len(fanModels))
					
					type fanRes struct {
						model engine.ModelCandidate
						resp  *ProxyResponse
					}
					fanCh := make(chan fanRes, len(fanModels))
					
					for _, m := range fanModels {
						go func(candidate engine.ModelCandidate) {
							mc := &http.Client{Timeout: 45 * time.Second} // Longer timeout for global search
							fanCh <- fanRes{
								model: candidate,
								resp:  s.g.forwardRequestInternal(mc, s.req, candidate, s.originalBody, true, nil),
							}
						}(m)
					}
					
					var winner *fanRes
					for j := 0; j < len(fanModels); j++ {
						res := <-fanCh
						if res.resp.Err == nil && res.resp.Status == 200 && res.resp.Stream != nil {
							if winner == nil {
								winner = &res
							} else {
								res.resp.Stream.Close()
							}
						}
					}

					if winner != nil {
						s.model = winner.model
						s.currentStream = winner.resp.Stream
						s.reader = bufio.NewReader(s.currentStream)
						s.finishReason = ""
						s.finishReasonSent = false
						s.firstChunkParsed = false
						s.continuationCount++

						// Inject switch marker
						s.injectTextChunk(fmt.Sprintf("\n\n[Switched to Model: %s | Provider: %s via Global Random Retry]\n\n", s.model.ID, s.model.Provider))

						log.Printf("[AUTO-CONTINUE] Failed stream global fan-out retry succeeded with %s(%s)", s.model.ID, s.model.Provider)
						success = true
						break
					}
					log.Printf("[AUTO-CONTINUE] Batch %d failed to find a working model.", batch+1)
				}

				if success {
					continue // Read from new stream
				}

				log.Printf("[AUTO-CONTINUE] All retry batches exhausted for empty stream retry")
				s.injectTextChunk("\n\n[FreeLLM Proxy Error: Empty or failed response from all providers after multiple retries. Connection closed.]\n\n")
			}

			// Check if we should continue (truncation)
			isTruncated := false
			if s.finishReason == "" && s.accumulatedText.Len() > 0 {
				isTruncated = true
				log.Printf("[AUTO-CONTINUE] Stream from %s(%s) terminated without finish_reason, demoting.", s.model.ID, s.model.Provider)
				s.g.DemoteModel(s.model.ID)
			} else if s.finishReason == "length" || s.finishReason == "max_tokens" {
				isTruncated = true
			}

			// If tool call is truncated, we can't "continue" it easily,
			// but we SHOULD retry the original request with a different model.
			if s.isToolCall && isTruncated {
				log.Printf("[AUTO-CONTINUE] Tool call truncated, triggering full retry instead of continuation.")
				// We reuse the "failed tool call" logic by ensuring it hits the retry block above in next loop
				// or just manually trigger a retry here.
				// For now, let's treat it as a failure so it might hit the retry block if we loop back.
				// But we are already at the end of the error handling.
				// Let's force a retry by resetting state and continuing the loop.
				if s.continuationCount < 5 {
					s.finishReason = "failed_tool_call" // This will trigger the retry block above in the next turn of the loop
					s.accumulatedText.Reset() // Treat it as empty to force a full retry
					continue
				}
			}

			// If last continuation added NO text, don't continue again
			if isTruncated && s.continuationCount > 0 && s.accumulatedText.Len() == s.lastAccumulatedLen {
				log.Printf("[AUTO-CONTINUE] No new text added in last continuation, stopping.")
				isTruncated = false
			}

			if isTruncated && s.continuationCount < 5 {
				s.lastAccumulatedLen = s.accumulatedText.Len()
				s.continuationCount++
				log.Printf("[AUTO-CONTINUE] Stream truncated, starting continuation attempt %d...", s.continuationCount)

				// Construct continuation payload
				var currentPayload map[string]interface{}
				if json.Unmarshal(s.originalBody, &currentPayload) == nil {
					if originalMsgs, ok := currentPayload["messages"].([]interface{}); ok {
						newMsgs := make([]interface{}, len(originalMsgs))
						copy(newMsgs, originalMsgs)
						newMsgs = append(newMsgs, map[string]interface{}{
							"role":    "assistant",
							"content": s.accumulatedText.String(),
						})
						newMsgs = append(newMsgs, map[string]interface{}{
							"role":    "user",
							"content": "continue",
						})

						newPayload := make(map[string]interface{})
						for k, v := range currentPayload {
							newPayload[k] = v
						}
						newPayload["messages"] = newMsgs
						newPayload["max_tokens"] = 8192
						newPayload["stream"] = true

						if newBody, err := json.Marshal(newPayload); err == nil {
							s.originalBody = newBody

							fanOutSize := 3
							remainingAlts := s.alternatives[s.fallbackIdx:]
							if fanOutSize > len(remainingAlts) {
								fanOutSize = len(remainingAlts)
							}
							
							fanModels := remainingAlts
							if len(fanModels) > fanOutSize {
								fanModels = remainingAlts[:fanOutSize]
							}
							s.fallbackIdx += len(fanModels)
							
							type fanRes struct {
								model engine.ModelCandidate
								resp  *ProxyResponse
							}
							fanCh := make(chan fanRes, len(fanModels)+1)
							
							// Race original model (if not demoted above) + alternatives
							go func() {
								// If we already demoted it due to abrupt stop, maybe we shouldn't race it first
								// but for "length" truncation it's fine.
								mc := &http.Client{Timeout: 0}
								fanCh <- fanRes{
									model: s.model,
									resp:  s.g.forwardRequestInternal(mc, s.req, s.model, newBody, true, nil),
								}
							}()

							for _, m := range fanModels {
								go func(candidate engine.ModelCandidate) {
									mc := &http.Client{Timeout: 0}
									fanCh <- fanRes{
										model: candidate,
										resp:  s.g.forwardRequestInternal(mc, s.req, candidate, newBody, true, nil),
									}
								}(m)
							}
							
							var winner *fanRes
							for j := 0; j < len(fanModels)+1; j++ {
								res := <-fanCh
								if res.resp.Err == nil && res.resp.Status == 200 && res.resp.Stream != nil {
									if winner == nil {
										winner = &res
									} else {
										res.resp.Stream.Close()
									}
								}
							}

							if winner != nil {
								s.model = winner.model
								s.currentStream = winner.resp.Stream
								s.reader = bufio.NewReader(s.currentStream)
								s.finishReason = "" 
								
								s.injectTextChunk(fmt.Sprintf("\n\n[Continued with Model: %s | Provider: %s]\n\n", s.model.ID, s.model.Provider))
								
								log.Printf("[AUTO-CONTINUE] Continuation attempt %d succeeded with model %s.", s.continuationCount, s.model.ID)
								continue // Read from new stream
							}
						}
					}
				}
			}

			s.eofReached = true
			s.err = err

			if err == io.EOF && s.g.ShuffleEnabled && !s.isToolCall {
				s.g.SetModelPrimary(s.model.ID)
				s.g.MarkProven(s.model.ID, s.model.Provider)
			}

			if !s.finishReasonSent {
				s.injectFinishReasonChunk("stop")
				s.finishReasonSent = true
			}

			if err == io.EOF {
				s.buffer.WriteString("data: [DONE]\n\n")
			}

			if s.buffer.Len() > 0 {
				return s.buffer.Read(p)
			}
			return 0, err
		}
	}

	return s.buffer.Read(p)
}

func (s *continuationStream) Close() error {
	if s.currentStream != nil {
		return s.currentStream.Close()
	}
	return nil
}

// recordProviderAuthFail tracks consecutive 401/402/403 failures per provider.
func (g *Gateway) recordProviderAuthFail(provider string) {
	g.cooldownMu.Lock()
	defer g.cooldownMu.Unlock()
	if g.providerCooldown == nil {
		g.providerCooldown = make(map[string]time.Time)
	}
	g.providerCooldown[provider] = time.Now().Add(10 * time.Minute)
	log.Printf("[ROUTER] Provider %s cooling down due to auth failure", provider)
}

// Complete provider URL mapping
func (g *Gateway) getProviderURL(modelID, provider string) string {
	// Config-file overrides win over the hardcoded switch below.
	if g != nil {
		g.providerMu.RLock()
		if url, ok := g.ProviderURLs[provider]; ok && url != "" {
			g.providerMu.RUnlock()
			return url
		}
		g.providerMu.RUnlock()
	}
	// Check for model-specific overrides (e.g. mapping deepseek models to siliconflow)
	if provider == "deepseek" && os.Getenv("DEEPSEEK_API_KEY") == "" {
		if os.Getenv("SILICONFLOW_API_KEY") != "" {
			// Change provider and potentially model ID
			provider = "siliconflow"
			if modelID == "deepseek-chat" {
				modelID = "deepseek-ai/DeepSeek-V3"
			} else if modelID == "deepseek-reasoner" {
				modelID = "deepseek-ai/DeepSeek-R1"
			}
		}
	}

	switch provider {
	case "openrouter":
		return "https://openrouter.ai/api/v1/chat/completions"
	case "groq":
		return "https://api.groq.com/openai/v1/chat/completions"
	case "github":
		return "https://models.inference.ai.azure.com/chat/completions"
	case "deepinfra":
		return "https://api.deepinfra.com/v1/openai/chat/completions"
	case "cerebras":
		return "https://api.cerebras.ai/v1/chat/completions"
	case "nvidia", "nvidia_nim":
		return "https://integrate.api.nvidia.com/v1/chat/completions"
	case "huggingface":
		return "https://api-inference.huggingface.co/models/" + modelID + "/v1/chat/completions"
	case "mistral":
		return "https://api.mistral.ai/v1/chat/completions"
	case "codestral":
		return "https://codestral.mistral.ai/v1/chat/completions"
	case "cohere":
		return "https://api.cohere.ai/v2/chat"
	case "sambanova":
		return "https://api.sambanova.ai/v1/chat/completions"
	case "fireworks":
		return "https://api.fireworks.ai/inference/v1/chat/completions"
	case "hyperbolic":
		return "https://api.hyperbolic.xyz/v1/chat/completions"
	case "cloudflare":
		aid := os.Getenv("CLOUDFLARE_ACCOUNT_ID")
		if aid == "" {
			return ""
		}
		return "https://api.cloudflare.com/client/v4/accounts/" + aid + "/ai/v1/chat/completions"
	case "opencode_zen":
		return "https://opencode.ai/zen/v1/chat/completions"
	case "ollama":
		return "http://localhost:11434/v1/chat/completions"
	case "lm_studio":
		return "http://localhost:1234/v1/chat/completions"
	case "anthropic":
		return "https://api.anthropic.com/v1/messages"
	case "gemini":
		return "https://generativelanguage.googleapis.com/v1beta/models/" + modelID + ":streamGenerateContent"
		case "openai":
		return "https://api.openai.com/v1/chat/completions"
	case "siliconflow":
		return "https://api.siliconflow.cn/v1/chat/completions"
	case "together":
		return "https://api.together.xyz/v1/chat/completions"
	case "novita":
		return "https://api.novita.ai/v3/chat/completions"
	case "nebius":
		return "https://api.studio.nebius.ai/v1/chat/completions"
	case "deepseek":
		return "https://api.deepseek.com/v1/chat/completions"
	case "ai21":
		return "https://api.ai21.com/v1/chat/completions"
	case "replicate":
		return "https://api.replicate.com/v1/chat/completions"
	case "dashscope":
		return "https://dashscope.aliyuncs.com/compatible-mode/v1/chat/completions"
	case "minimax":
		return "https://api.minimax.chat/v1/chat/completions"
	case "moonshot":
		return "https://api.moonshot.cn/v1/chat/completions"
	case "stepfun":
		return "https://api.stepfun.com/v1/chat/completions"
	case "zhipu":
		return "https://open.bigmodel.cn/api/paas/v4/chat/completions"
	case "internlm":
		return "https://internlm-chat.intern-ai.org.cn/v1/chat/completions"
	case "arcee":
		return "https://api.arcee.ai/v1/chat/completions"
	case "perplexity":
		return "https://api.perplexity.ai/v1/chat/completions"
	case "xai":
		return "https://api.x.ai/v1/chat/completions"
	case "hunyuan":
		return "https://api.hunyuan.cloud.tencent.com/v1/chat/completions"
	}
	return ""
}

// API key resolution for all providers (with NVIDIA fallback)
func (g *Gateway) getAPIKey(provider string) string {
	key := ""
	switch provider {
	case "openrouter":
		key = os.Getenv("OPENROUTER_API_KEY")
	case "groq":
		key = os.Getenv("GROQ_API_KEY")
	case "github":
		key = os.Getenv("GITHUB_TOKEN")
	case "deepinfra":
		key = os.Getenv("DEEPINFRA_API_KEY")
	case "cerebras":
		key = os.Getenv("CEREBRAS_API_KEY")
	case "huggingface":
		key = os.Getenv("HUGGINGFACE_API_KEY")
	case "nvidia", "nvidia_nim":
		key = os.Getenv("NVIDIA_NIM_API_KEY")
		if key == "" {
			key = os.Getenv("NVIDIA_API_KEY")
		}
	case "mistral":
		key = os.Getenv("MISTRAL_API_KEY")
	case "codestral":
		key = os.Getenv("CODESTRAL_API_KEY")
	case "cohere":
		key = os.Getenv("COHERE_API_KEY")
	case "sambanova":
		key = os.Getenv("SAMBANOVA_API_KEY")
	case "fireworks":
		key = os.Getenv("FIREWORKS_API_KEY")
	case "hyperbolic":
		key = os.Getenv("HYPERBOLIC_API_KEY")
	case "cloudflare":
		key = os.Getenv("CLOUDFLARE_API_KEY")
	case "opencode_zen":
		key = os.Getenv("OPENCODE_ZEN_API_KEY")
	case "anthropic":
		key = os.Getenv("ANTHROPIC_API_KEY")
	case "gemini":
		key = os.Getenv("GEMINI_API_KEY")
	case "siliconflow":
		key = os.Getenv("SILICONFLOW_API_KEY")
	case "together":
		key = os.Getenv("TOGETHER_API_KEY")
	case "novita":
		key = os.Getenv("NOVITA_API_KEY")
	case "nebius":
		key = os.Getenv("NEBIUS_API_KEY")
	case "deepseek":
		key = os.Getenv("DEEPSEEK_API_KEY")
	case "ai21":
		key = os.Getenv("AI21_API_KEY")
	case "replicate":
		key = os.Getenv("REPLICATE_API_TOKEN")
	case "dashscope":
		key = os.Getenv("DASHSCOPE_API_KEY")
	case "minimax":
		key = os.Getenv("MINIMAX_API_KEY")
	case "moonshot":
		key = os.Getenv("MOONSHOT_API_KEY")
	case "stepfun":
		key = os.Getenv("STEPFUN_API_KEY")
	case "zhipu":
		key = os.Getenv("ZHIPU_API_KEY")
	case "internlm":
		key = os.Getenv("INTERNLM_API_KEY")
	case "arcee":
		key = os.Getenv("ARCEE_API_KEY")
	case "perplexity":
		key = os.Getenv("PERPLEXITY_API_KEY")
	case "xai":
		key = os.Getenv("XAI_API_KEY")
	case "hunyuan":
		key = os.Getenv("HUNYUAN_API_KEY")
	}

	// Dynamic provider fallback:
	// If deepseek key is missing, try siliconflow key for deepseek models.
	if key == "" && provider == "deepseek" {
		sfKey := os.Getenv("SILICONFLOW_API_KEY")
		if sfKey != "" {
			return sfKey
		}
	}

	return key
}

func (g *Gateway) transformRequest(req *http.Request, provider string) {
	req.Header.Set("Content-Type", "application/json")
	apiKey := g.getAPIKey(provider)
	if apiKey == "" {
		return
	}
	if provider == "anthropic" {
		req.Header.Set("x-api-key", apiKey)
		req.Header.Set("anthropic-version", "2023-06-01")
	} else {
		req.Header.Set("Authorization", "Bearer "+apiKey)
	}
}

func (g *Gateway) handleModels(w http.ResponseWriter, r *http.Request) {
	type ME struct {
		ID      string `json:"id"`
		Object  string `json:"object"`
		Created int64  `json:"created"`
		OwnedBy string `json:"owned_by"`
	}
	resp := struct {
		Object string `json:"object"`
		Data   []ME   `json:"data"`
	}{
		Object: "list",
		Data: []ME{
			{"free-llm", "model", time.Now().Unix(), "freellm"},
			{"free-llm-fallback", "model", time.Now().Unix(), "freellm"},
			{"free-llm-plain", "model", time.Now().Unix(), "freellm"},
			{"gpt-4o", "model", time.Now().Unix(), "freellm"},
			{"gpt-4o-mini", "model", time.Now().Unix(), "freellm"},
			{"gpt-4-turbo", "model", time.Now().Unix(), "freellm"},
			{"gpt-3.5-turbo", "model", time.Now().Unix(), "freellm"},
			{"o1", "model", time.Now().Unix(), "freellm"},
			{"o1-mini", "model", time.Now().Unix(), "freellm"},
			{"o3-mini", "model", time.Now().Unix(), "freellm"},
			{"claude-3-5-sonnet-20241022", "model", time.Now().Unix(), "freellm"},
			{"claude-3-7-sonnet-20250219", "model", time.Now().Unix(), "freellm"},
			{"claude-sonnet-4-20250514", "model", time.Now().Unix(), "freellm"},
			{"claude-opus-4-20250514", "model", time.Now().Unix(), "freellm"},
			{"claude-haiku-4-20250514", "model", time.Now().Unix(), "freellm"},
			{"claude-3-5-haiku-20241022", "model", time.Now().Unix(), "freellm"},
			{"gemini-3-flash", "model", time.Now().Unix(), "freellm"},
			{"gemini-3.5-flash", "model", time.Now().Unix(), "freellm"},
			{"gemini-3.1-pro", "model", time.Now().Unix(), "freellm"},
				},
	}
	for _, m := range g.GetModels() {
		resp.Data = append(resp.Data, ME{m.ID, "model", time.Now().Unix(), m.Provider})
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(resp)
}

func (g *Gateway) RestoreQueue() {
	if g.DB == nil {
		return
	}
	pending, err := db.GetPendingRequests(g.DB)
	if err != nil || len(pending) == 0 {
		return
	}
	log.Printf("Restoring %d pending requests...", len(pending))
	for _, p := range pending {
		req, _ := http.NewRequest(p.Method, p.URL, bytes.NewBuffer(p.Body))
		job := &RequestJob{
			Request:  req,
			Response: make(chan *ProxyResponse, 1),
			Ctx:      context.Background(),
			DBID:     p.ID,
		}
		select {
		case g.Queue <- job:
		default:
		}
	}
}

func (g *Gateway) logUsage(modelID string, reqBody, respBody []byte) {
	if g.DB == nil {
		return
	}
	pt, ct := len(reqBody)/4, len(respBody)/4
	if respBody != nil {
		var r struct {
			Usage struct {
				P int `json:"prompt_tokens"`
				C int `json:"completion_tokens"`
			} `json:"usage"`
		}
		if json.Unmarshal(respBody, &r) == nil && r.Usage.P > 0 {
			pt, ct = r.Usage.P, r.Usage.C
		}
	} else {
		pt, ct = 0, 0
	}
	db.LogUsage(g.DB, modelID, pt, ct)
}

// writeJSONError sends an OpenAI-compatible error response
func writeJSONError(w http.ResponseWriter, status int, message, code, param string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"error": map[string]interface{}{
			"message": message,
			"type":    "server_error",
			"param":   param,
			"code":    code,
		},
	})
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// SetModelPrimary moves a model to position 0 (top of rankings)
func (g *Gateway) SetModelPrimary(modelID string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	for i, m := range g.RankedModels {
		if m.ID == modelID {
			if i == 0 {
				return
			}
			model := g.RankedModels[i]
			copy(g.RankedModels[1:i+1], g.RankedModels[0:i])
			g.RankedModels[0] = model
			return
			}
		}
}

// PromoteModel moves a model from fallback into the primary group
func (g *Gateway) PromoteModel(modelID string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	idx := -1
	for i, m := range g.RankedModels {
		if m.ID == modelID {
			idx = i
			break
		}
	}
	if idx < 0 || idx < g.PrimaryCount {
		return // already primary or not found
	}
	// Swap with the last primary model
	lastPrimary := g.PrimaryCount - 1
	g.RankedModels[idx], g.RankedModels[lastPrimary] = g.RankedModels[lastPrimary], g.RankedModels[idx]
}

// DemoteModel moves a model to the end of the rankings
func (g *Gateway) DemoteModel(modelID string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	idx := -1
	for i, m := range g.RankedModels {
		if m.ID == modelID {
			idx = i
			break
		}
	}
	if idx < 0 {
		return
	}
	model := g.RankedModels[idx]
	// Remove from current position
	g.RankedModels = append(g.RankedModels[:idx], g.RankedModels[idx+1:]...)
	// Append to end
	g.RankedModels = append(g.RankedModels, model)
	log.Printf("[ROUTER] Demoted model %s to end of rankings", modelID)
}

// SetAsFallback moves a model to the first position in the fallback group (position = PrimaryCount)
func (g *Gateway) SetAsFallback(modelID string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	idx := -1
	for i, m := range g.RankedModels {
		if m.ID == modelID {
			idx = i
			break
		}
	}
	if idx < 0 {
		return // not found
	}
	target := g.PrimaryCount
	if target >= len(g.RankedModels) {
		target = len(g.RankedModels) - 1
	}
	if idx == target {
		return // already at target position
	}
	model := g.RankedModels[idx]
	// Shift items between idx and target
	if idx < target {
		// Moving down: shift items up
		copy(g.RankedModels[idx:target], g.RankedModels[idx+1:target+1])
	} else {
		// Moving up: shift items down
		copy(g.RankedModels[target+1:idx+1], g.RankedModels[target:idx])
	}
	g.RankedModels[target] = model
}

// MoveModelUp moves a model one position higher in the rankings
func (g *Gateway) MoveModelUp(modelID string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	for i, m := range g.RankedModels {
		if m.ID == modelID && i > 0 {
			g.RankedModels[i], g.RankedModels[i-1] = g.RankedModels[i-1], g.RankedModels[i]
			return
		}
	}
}

// MoveModelDown moves a model one position lower in the rankings
func (g *Gateway) MoveModelDown(modelID string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	for i, m := range g.RankedModels {
		if m.ID == modelID && i < len(g.RankedModels)-1 {
			g.RankedModels[i], g.RankedModels[i+1] = g.RankedModels[i+1], g.RankedModels[i]
			return
		}
	}
}

// ShuffleModels promotes the winner and cycles out participants
func (g *Gateway) ShuffleModels(winner engine.ModelCandidate, participants []engine.ModelCandidate) {
	g.mu.Lock()
	defer g.mu.Unlock()

	if len(g.RankedModels) == 0 {
		return
	}

	log.Printf("[SHUFFLE] Winner: %s(%s) from %d participants", winner.ID, winner.Provider, len(participants))

	// 1. Move winner to index 0 (Primary Slot #1)
	winnerIdx := -1
	for i, m := range g.RankedModels {
		if m.ID == winner.ID && m.Provider == winner.Provider {
			winnerIdx = i
			break
		}
	}
	if winnerIdx >= 0 {
		model := g.RankedModels[winnerIdx]
		// Remove from old position
		g.RankedModels = append(g.RankedModels[:winnerIdx], g.RankedModels[winnerIdx+1:]...)
		// Prepend to front
		g.RankedModels = append(engine.RankedModels{model}, g.RankedModels...)
	}

	// 2. Demote all participants (except the winner) to fallback group (position = PrimaryCount)
	for _, p := range participants {
		if p.ID == winner.ID && p.Provider == winner.Provider {
			continue
		}
		// Find current index of p
		idx := -1
		for i, m := range g.RankedModels {
			if m.ID == p.ID && m.Provider == p.Provider {
				idx = i
				break
			}
		}
		if idx >= 0 {
			// Move to end of PrimaryCount or end of list if already fallback
			model := g.RankedModels[idx]
			g.RankedModels = append(g.RankedModels[:idx], g.RankedModels[idx+1:]...)
			
			// Insert at PrimaryCount (first fallback slot)
			target := g.PrimaryCount
			if target > len(g.RankedModels) {
				target = len(g.RankedModels)
			}
			g.RankedModels = append(g.RankedModels[:target], append(engine.RankedModels{model}, g.RankedModels[target:]...)...)
		}
	}

	// 3. To keep it fresh, we promote random models from fallback to Primary if needed.
	// Actually, the demotion already pushed some fallback models up into Primary range (index < PrimaryCount).
	// But let's explicitly pick some random fallback models and move them into the top 10
	// to ensure variety.
	if len(g.RankedModels) > g.PrimaryCount {
		fallbackRange := g.RankedModels[g.PrimaryCount:]
		if len(fallbackRange) > 0 {
			importCount := len(participants) - 1 // How many we just demoted
			if importCount < 1 { importCount = 1 }
			if importCount > 3 { importCount = 3 }
			
			for i := 0; i < importCount; i++ {
				sourceIdx := i % len(fallbackRange)
				// Promotion logic: move fallback[sourceIdx] to index 1..PrimaryCount-1
				model := fallbackRange[sourceIdx]
				
				// Remove from fallback
				actualIdx := g.PrimaryCount + sourceIdx
				if actualIdx < len(g.RankedModels) {
					g.RankedModels = append(g.RankedModels[:actualIdx], g.RankedModels[actualIdx+1:]...)
					// Insert at a random position in the primary group (but not index 0)
					insertPos := 1
					if g.PrimaryCount > 2 {
						insertPos = 1 + (time.Now().Nanosecond() % (g.PrimaryCount - 1))
					}
					if insertPos >= len(g.RankedModels) {
						insertPos = len(g.RankedModels)
					}
					g.RankedModels = append(g.RankedModels[:insertPos], append(engine.RankedModels{model}, g.RankedModels[insertPos:]...)...)
				}
			}
		}
	}
}


// RouteMessage routes a text message through the FreeLLM gateway.
// Used by the A2A server to process agent tasks via the LLM routing pipeline.
func (g *Gateway) RouteMessage(ctx context.Context, message string, model string) (string, error) {
	// Build an internal chat completion request
	payload := map[string]interface{}{
		"model":      model,
		"messages":   []map[string]interface{}{{"role": "user", "content": message}},
		"max_tokens": 1024,
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return "", fmt.Errorf("marshal request: %w", err)
	}

	// Create internal HTTP request to our own server
	url := fmt.Sprintf("http://127.0.0.1:%d/v1/chat/completions", g.Port)
	req, err := http.NewRequestWithContext(ctx, "POST", url, bytes.NewReader(body))
	if err != nil {
		return "", fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-FreeLLM-Priority", "high")
	req.Header.Set("Authorization", "Bearer sk-freellm")

	resp, err := g.Client.Do(req)
	if err != nil {
		return "", fmt.Errorf("internal request failed: %w", err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("read response: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("internal request returned status %d: %s", resp.StatusCode, string(respBody[:min(len(respBody), 200)]))
	}

	// Parse the OpenAI response to extract content
	var oaiResp struct {
		Choices []struct {
			Message struct {
				Content json.RawMessage `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(respBody, &oaiResp); err != nil {
		return "", fmt.Errorf("parse response: %w", err)
	}

	if len(oaiResp.Choices) == 0 {
		return "", fmt.Errorf("no choices in response")
	}

	var content string
	if err := json.Unmarshal(oaiResp.Choices[0].Message.Content, &content); err != nil {
		// Content might be an array of content blocks
		return string(oaiResp.Choices[0].Message.Content), nil
	}

	return content, nil
}

// transformPlaintextToolCalls parses common plaintext tool call patterns and converts them
// into formal OpenAI tool_calls objects.
func (g *Gateway) transformPlaintextToolCalls(respBody []byte) []byte {
	var resp map[string]interface{}
	if err := json.Unmarshal(respBody, &resp); err != nil {
		return respBody
	}
	choices, ok := resp["choices"].([]interface{})
	if !ok || len(choices) == 0 {
		return respBody
	}
	choice, ok := choices[0].(map[string]interface{})
	if !ok {
		return respBody
	}
	msg, ok := choice["message"].(map[string]interface{})
	if !ok {
		return respBody
	}

	content, ok := msg["content"].(string)
	if !ok || content == "" {
		return respBody
	}

	// If already has formal tool_calls, skip
	if _, hasToolCalls := msg["tool_calls"]; hasToolCalls {
		return respBody
	}

	var toolCalls []interface{}

	// Common plaintext tool call patterns that some models output:
	//
	// 1. <tool_call><function=name><parameter=key>value</parameter></function></tool_call>
	// 2. <tool_call>{"name":"...","arguments":{...}}</tool_call>
	// 3. [TOOL_CALL] {tool:"name",args:{...}} [/TOOL_CALL]
	// 4. ```bash\n...\n```  (triple backtick code blocks)

	// Pattern 1 (most common from free models): <tool_call> wrapping <function> or JSON
	reToolCall := regexp.MustCompile(`(?s)<tool_call>\s*(.*?)\s*</tool_call>`)
	for _, m := range reToolCall.FindAllStringSubmatch(content, -1) {
		inner := m[1]

		// Try JSON: {"name":"...","arguments":{...}}
		var tool struct {
			Name      string                 `json:"name"`
			Arguments map[string]interface{} `json:"arguments"`
		}
		if err := json.Unmarshal([]byte(inner), &tool); err == nil && tool.Name != "" {
			argsJson, _ := json.Marshal(tool.Arguments)
			toolCalls = append(toolCalls, map[string]interface{}{
				"id":   fmt.Sprintf("call_%d", rand.Intn(1000000)),
				"type": "function",
				"function": map[string]interface{}{
					"name":      tool.Name,
					"arguments": string(argsJson),
				},
			})
			continue
		}

		// Try <function=name> with <parameter=key>value</parameter>
		reFunc := regexp.MustCompile(`(?s)<function=([^>]+)>\s*(.*?)\s*</function>`)
		for _, fm := range reFunc.FindAllStringSubmatch(inner, -1) {
			name := fm[1]
			args := make(map[string]interface{})
			reParam := regexp.MustCompile(`(?s)<parameter=([^>]+)>(.*?)</parameter>`)
			for _, pm := range reParam.FindAllStringSubmatch(fm[2], -1) {
				key := strings.TrimSpace(pm[1])
				val := strings.TrimSpace(pm[2])
				args[key] = val
			}
			argsJson, _ := json.Marshal(args)
			toolCalls = append(toolCalls, map[string]interface{}{
				"id":   fmt.Sprintf("call_%d", rand.Intn(1000000)),
				"type": "function",
				"function": map[string]interface{}{
					"name":      name,
					"arguments": string(argsJson),
				},
			})
		}
	}

	// Pattern 2: [TOOL_CALL] ... [/TOOL_CALL]
	reBracket := regexp.MustCompile(`(?s)\[TOOL_CALL\]\s*(.*?)\s*\[/TOOL_CALL\]`)
	for _, m := range reBracket.FindAllStringSubmatch(content, -1) {
		inner := m[1]
		var tool struct {
			Tool string                 `json:"tool"`
			Args map[string]interface{} `json:"args"`
		}
		if err := json.Unmarshal([]byte(inner), &tool); err == nil && tool.Tool != "" {
			argsJson, _ := json.Marshal(tool.Args)
			toolCalls = append(toolCalls, map[string]interface{}{
				"id":   fmt.Sprintf("call_%d", rand.Intn(1000000)),
				"type": "function",
				"function": map[string]interface{}{
					"name":      tool.Tool,
					"arguments": string(argsJson),
				},
			})
		}
	}

	// Pattern 3: Triple backtick bash/python blocks
	reCode := regexp.MustCompile("(?s)```(bash|python)\n(.*?)\n```")
	for _, m := range reCode.FindAllStringSubmatch(content, -1) {
		lang := m[1]
		code := m[2]
		toolName := "bash"
		if lang == "python" {
			toolName = "python"
		}
		args := map[string]interface{}{
			"command": code,
		}
		argsJson, _ := json.Marshal(args)
		toolCalls = append(toolCalls, map[string]interface{}{
			"id":   fmt.Sprintf("call_%d", rand.Intn(1000000)),
			"type": "function",
			"function": map[string]interface{}{
				"name":      toolName,
				"arguments": string(argsJson),
			},
		})
	}

	if len(toolCalls) > 0 {
		// Check if finish_reason needs updating
		if fr, ok := choice["finish_reason"]; !ok || fr == nil || fmt.Sprintf("%v", fr) == "stop" {
			choice["finish_reason"] = "tool_calls"
		}
		msg["tool_calls"] = toolCalls
	}

	if merged, err := json.Marshal(resp); err == nil {
		return merged
	}
	return respBody
}
