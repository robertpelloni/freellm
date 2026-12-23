# Changelog

## [Unreleased] - 2026-12-23 shell recovered (build green + proxy flaky red; docs only, no version bump)
### Verified shell (escalated path, clock `2026-12-22T22:30:02-05:00`)
- `git fetch origin` ok, `main...origin/main` in sync; submodule sync terminally blocked (`no submodule mapping for third_party/LLMLingua`, `.gitmodules` maps only absent `freellm_repo`). `go build ./...` EXIT 0; `go test ./internal/ui/` ok; `go test ./internal/transform/` ok; `go test ./internal/proxy/` FAIL (`TestGatewayQueueing` "Job did not reach queue"; routing/fallback PASS). Flaky: isolated `-run TestGatewayQueueing` passes — root cause is pre-existing `NewGateway` hardcoding `MaxActive: 50` while the test passes 0 to force queueing, so `workerLoop` drains raci-ly. No code fix (Robert call); commit leg stopped per ladder. `go vet` clean; `gofmt -l` 32 files (pre-existing drift, informational).
- Flake since confirmed over 5 runs (FAIL/PASS/FAIL/PASS/combined-FAIL, always the same queueing test; routing/fallback always PASS; engine/transform/ui ok). `git diff --stat` confirms the dirty tree is all pre-existing multi-lane work, nothing staged. Edge `:9222` still refused on re-probe.
### Verified live shell (GET-only, no POSTs)
- Edge `:9222/json/list` connection refused (no CDP listeners, no sweep/send, tabs untouched); proxy liveness + readiness 200 (`healthy/db Not connected`); dashboard `:8080/` 404 (down, port held by another lane — no restart attempted).
### Unknown/blocked
- Full CDP crawl with listeners, Muse.ai sweep/send (needs Robert + 2-model consensus), submodule mapping decision, commit/push. No commit/push — checks did not pass.

## [Unreleased] - 2026-12-23 loop continuation (shell-free re-verify; docs only, no version bump)
### Verified live shell-free (fresh)
- Edge `GET :9222/json/list` refused 10061 (CDP unavailable, no tab context, no drive/send, tabs untouched); proxy `GET :4000/health/liveness` 200 `I'm alive!`; `GET :4000/health/readiness` 200 `healthy/db Not connected`; dashboard `GET :8080/` 404 (down). GET-only, no POSTs.
### Verified by read/search (reported, live-unverified)
- Tier-1 markers hold: `SetProviderURL`/`ConfigureRedis`/`Drain` (`server.go:205,223,255-267`), quit 5s drain (`main.go:1156-1162`) + empty `onExit` (`:1168`), no `http.Server`/`Shutdown` (intake/SQLite close still open); `mapping.go:71-93` anthropic+mistral via `transform.Parse`, gemini local; `go.mod` no `replace`. Tier-2 markers hold: `handleLogs` `?limit=` + ASC reverse, `handleConfig` 405, `ConfigPath` injection, 10 tabs + `showTab` guard + `refreshSystem`, `sitemap.xml` present. Secrets only `HANDOFF.md` pattern list; `VERSION.md` 4.6.3.
### Unknown/blocked
- `powershell` refused at open (`windows_elevated setup_required`, never started); `go build/test`, gofmt, `git fetch/pull`, submodule sync, full crawl with listeners, Muse.ai sweep/send (needs Robert + 2-model consensus), commit/push. No commit/push — checks could not pass.

## [Unreleased] - 2026-12-23 loop pass (shell-free gap closeout; docs only, no version bump)
### Verified live shell-free (fresh)
- Edge `GET :9222/json/list` refused 10061 (CDP unavailable); dashboard `GET :8080/` 404 (down); proxy `GET :4000/health/liveness` 200 `I'm alive!`; `GET :4000/health/readiness` 200 `healthy/db Not connected`. No CDP drive, no Muse.ai send, tabs untouched.
### Verified by read/search (reported, live-unverified)
- 10 tabs + panels incl Providers + System; `showTab` guard; map-normalize; `refreshSystem`; UI 14 handlers + `/` + `/static/`; proxy route shape; tray live-only with zero dead anchors; `sitemap.xml` 14 locs; `transform.Parse` + `mapping.go` delegation (gemini local); `SetProviderURL`/`ConfigureRedis`/`Drain`; `Providers` + `RedisCfg`; `handleLogs` `?limit=` + ASC reverse; `handleConfig` 405; 15 `Test` funcs; CI `build` + `test-ui` + `test-proxy` required; `go.mod` no `replace`; `.gitmodules` only `freellm_repo` absent; secrets only `HANDOFF.md` pattern list; `VERSION.md` 4.6.3.
### Unknown/blocked
- `powershell` sandbox `windows_elevated setup_required`; `go build/test`, gofmt, `git fetch/pull`, submodule sync, full crawl with listeners, Muse.ai sweep/send (needs Robert + 2-model consensus), commit/push. No commit/push — checks could not pass.

## [Unreleased] - 2026-12-23 loop continuation (drain seam re-verified; docs only, no version bump)
### Clock
- No shell-free clock source, no loop-start timestamp — 29m elapsed unverifiable; no new shell retry.
### Verified live shell-free (fresh)
- Edge `:9222/json/list` refused 10061 (CDP unavailable); dashboard `:8080/` + proxy liveness approval-blocked headless (prior carries as reported). No CDP drive/send, tabs untouched.
### Verified by read/search (reported, live-unverified)
- Drain seam unchanged (`server.go:255-267`, `main.go:1156-1168`, no `http.Server`/`Shutdown`); Tier-1/2 markers hold (overrides, `mapping.go:71-93`, logs `?limit=` + reverse, `handleConfig` 405, 10 tabs + guards, tray live-only, `sitemap.xml`); secrets only `HANDOFF.md` pattern list.
### Unknown/blocked
- `go build/test`, gofmt, `git fetch/pull`, submodule sync, full crawl, Muse.ai sweep/send (needs Robert + 2-model consensus), commit/push. No commit/push — checks could not pass.

## [Unreleased] - 2026-12-23 loop pass (powershell down, Edge 200 no-Muse-tab, proxy alive, dashboard 404; docs only, no version bump)
### Verified live shell-free (fresh)
- Edge `GET :9222/json/list` 200, full list 106 lines has no `muse.ai` tab (prior `C77D49B413F3215864274AF14F43EDBA` absent); no CDP drive/send, tabs untouched.
- Proxy `GET :4000/health/liveness` 200 `I'm alive!`; `GET :4000/health/readiness` 200 `healthy/db Not connected`; `GET :4000/health` 401 (gate by design); dashboard `GET :8080/` 404 (down).
### Verified by read/search (reported, live-unverified)
- Single-project scope; `VERSION.md` 4.6.3; Tier 1 file-complete (transform delegation, `SetProviderURL`/`ConfigureRedis`/`Drain` + `WatchConfig` seeding); Tier 2 file-complete (UI handlers/tabs, `ConfigPath`, logs `?limit=` + ASC reverse, 405s); Tier 3 warm via `IDEAS.md`; secret sweep hits only `HANDOFF.md` pattern list; placeholder key location `claude-freellm.bat` noted, no values.
### Unknown/blocked
- `powershell` sandbox `windows_elevated setup_required` (never started); `go build/test`, gofmt, `git fetch/pull`, submodule sync, full crawl with listeners, Muse.ai sweep/send (needs Robert go-ahead + 2-model consensus), commit/push. No commit/push — checks could not pass.

## [Unreleased] - 2026-12-22 loop pass (powershell down, Edge refused, web_fetch approval-blocked; docs only, no version bump)
### Verified shell-free (read/search this pass)
- Single-project scope; `freellm_repo` absent; `.gitmodules` only `freellm_repo`; `go.mod` no `replace`; UI 14 handlers + `/` + `/static/`; proxy `ServeHTTP` routes; 10 tabs + `showTab` guard; `sitemap.xml` 14 locs; `SetProviderURL`/`ConfigureRedis`/`Drain`; `ConfigPath` injection; `handleLogs` `?limit=` + ASC reverse; `handleConfig` 405; `transform.Parse` delegation (gemini local); tray live-only; secrets only `HANDOFF.md` pattern list; `VERSION.md` 4.6.3.
### Verified live shell-free
- `GET :9222/json/list` actively refused 10061 (Edge down); `GET :8080/` + `GET :4000/health/liveness` approval-blocked headless (prior down carried as reported). No CDP drive/send, tabs untouched.
### Unknown/blocked
- `powershell` sandbox `windows_elevated setup_required` (never started); `go build/test`, gofmt, `git fetch/pull`, submodule sync, full crawl, Muse.ai sweep, commit/push. No commit/push — checks could not pass.

## [Unreleased] - 2026-12-22 loop pass (shell refused, Edge refused, dashboard 404; docs only, no version bump)
### Verified live shell-free
- `web_fetch GET :9222/json/list` refused (actively refused 10061, Edge CDP unavailable); `GET :8080/` 404 (dashboard down); `GET :4000/health/liveness` `network access denied` (proxy unknown this pass). No CDP drive/send, tabs untouched.
### Verified by read/search (reported, live-unverified)
- UI 14 handlers (`server.go:71-84`) + `/` + `/static/`; proxy 11-route shape (`server.go:302-379`); `sitemap.xml` 14 locs present; tray retargets live-only (`main.go:951-983,1061-1065`), zero dead anchors; `showTab` null-guard; `transform.Parse` delegation (no `FromGemini`); `SetProviderURL`/`ConfigureRedis`/`Drain` + `RedisCfg`; `handleLogs` `?limit=` + ASC reverse; `handleConfig` 405; `go.mod` no `replace`; `.gitmodules` maps only `freellm_repo`; secret sweep zero hits; `VERSION.md` 4.6.3.
### Unknown/blocked
- `go build/test`, gofmt, `git fetch/pull`, submodule sync, full crawl with listeners, Muse.ai sweep, commit/push. No commit/push — checks could not pass. No deploy, send, or secrets touched.

## [Unreleased] - 2026-12-22 loop re-verify (shell-verified build/tests; no version bump, no behavior change)
### Verified live shell-free (fresh)
- Edge `GET :9222/json/list` 200 (Muse tab id `C77D49B413F3215864274AF14F43EDBA` present in list); no CDP drive/send, tabs untouched.
- Proxy `GET :4000/health/liveness` 200 `I'm alive!`; `GET :4000/health/readiness` 200 `healthy/db Not connected`; `GET :4000/health` 401; `GET :4000/v1/models` 401; `GET :4000/api/sessions` 404; `GET :4000/a2a/agents` 405; dashboard `GET :8080/` 404; `GET :8080/api/rankings` 404.
### Verified shell 2026-12-22T14:02-05:00 (fresh)
- `go build ./...` EXIT 0; `go test -count=1 ./internal/ui/` ok; `go test -count=1 ./internal/transform/` ok; `go test -count=1 ./internal/proxy/` ok (incl `TestRoutingLogic`/`TestFallbackGroup`); `go vet` ui/proxy/transform clean; `gofmt -l` 32 files flagged (pre-existing drift, informational per CI).
- Shell route crawl (GET-only, no POSTs): proxy liveness/readiness 200; `/health` + `/v1/models` 401; `/api/sessions` 404; agent-card 404; `/a2a/agents` 405; dashboard `/`, `/api/rankings`, `/api/metrics`, `/api/logs?limit=5`, `/api/savings`, `/api/config`, `/api/providers/health`, `/static/js/app.js`, `/static/css/style.css`, `/sitemap.xml` all 404 (dashboard process down, not a manifest bug).
### Reported (read/search, live-unverified)
- Tier-1/Tier-2 markers hold: `transform.Parse` delegation, provider overrides + `WatchConfig` seeding, `ConfigureRedis`, 5s `Drain`, `handleLogs` `?limit=` + ASC reverse, `handleConfig` 405 + 405 guards, 10 tabs + `showTab` guard, `sitemap.xml` present, `go.mod` no `replace`, secrets only `HANDOFF.md` pattern list.
### Unknown/blocked (needs Robert)
- `git fetch` ok, in sync with `origin/main`; submodule sync blocked (`no submodule mapping for third_party/LLMLingua`, `.gitmodules` maps only `freellm_repo` path absent); full crawl with CDP listeners (no drive tool in session); Muse.ai sweep/send (needs Robert go-ahead + 2-model consensus); commit/push (held: mixed-provenance tree, see HANDOFF).

## [Unreleased] - 2026-12-22 sitemap closeout (shell-free, verified vs reported; no version bump)
### Implemented file-only (reported, needs serve check)
- Added `internal/ui/static/sitemap.xml` (14 locs: `/`, 10 tab fragments, `/static/js/app.js`, `/static/css/style.css`); served by existing `staticFS` + `/` fallback, `go:embed static/*` needs no code change. Closes the last Milestone 16 file gap.

## [Unreleased] - 2026-12-22 (shell-free, verified vs reported; no version bump, no behavior change)
### Verified live shell-free
- Edge `GET :9222/json/list` 200 with Muse tab `id C77D49B413F3215864274AF14F43EDBA` (`https://muse.ai/`); no CDP drive/send, tabs untouched.
- Proxy `GET :4000/health/liveness` 200 `I'm alive!`; readiness 200 `healthy/db Not connected`; dashboard `GET :8080/` 404 (down).
- 2026-12-22 closeout sweep: Edge `:9222/json/list` 200 (tab list returned; Muse tab not in visible truncated slice, prior id carries as reported); UI `:8080/api/logs?limit=5`, `/api/metrics`, `/api/providers/health`, `/api/config`, `/static/css/style.css` all 404 (dashboard down); proxy `GET :4000/a2a` 404; shell re-refused (`sandbox enforcement unavailable`, never started).

### Reported (read/search, live-unverified)
- Tier-1/Tier-2 parity markers hold: `transform.Parse` delegation, provider overrides + `WatchConfig` seeding, `ConfigureRedis`, 5s `Drain`, `handleLogs` `?limit=` + ASC reverse, `handleConfig` 405, 10 tabs + `showTab` guard + map-normalize, `refreshSystem` fallback, tray retargets, `go.mod` no `replace`.

### Unknown (needs healthy shell + Robert)
- `go build/test`, gofmt, git/submodule sync, full crawl, Muse.ai sweep, commit/push.

## [4.6.3] - 2026-12-13
> Doc-drift closure (no code changed). Per-version notes between 4.5.0 and
> 4.6.3 were never recorded in-tree, so the entries below are grouped, not
> version-split. Reconstructed from `.git/logs/HEAD` commit messages,
> `HANDOFF.md` (v4.5.2), `LANDSCAPE_2026.md` (2026-11-27), and `README.md`
> status. Shell was unavailable, so no `git log` / build / test re-verification
> was run for this entry.

### Added
- OAuth token handling plus tests (`8df450f1`).
- Crash-log capture, dashboard model sync, restored stability-metrics collector, single cross-platform binary.
- Linux headless binary and `freellm-linux` / `clean-freellm` merges.
- Model-name logging after each routed message (`[PROXY] Routed to:`); tray title bar shows current primary model; dynamic tray context-menu slots (15 primary, 50 fallback — verified in `cmd/app/main.go:379-382`; corrected 2026-12-14, was misstated as 10/20).
- `LANDSCAPE_2026.md` (2026-11-27) live `/models` + latency-probe survey with probe artifacts (`landscape_probe.py`, `landscape_probe_targets.json`, `landscape_discovery.json`, `landscape_probe_results.json`); `KnownModels` rebuilt to 46 models with corrected exclusions.

### Fixed
- Cross-platform build and `transformPlaintextToolCalls` restore (2026-07-07).
- Restored `RouterEvent` telemetry channel and systray `go.sum` for Windows and cross-platform builds (`fdfc74d4`).
- Exponential backoff on 429 with per-model rate-limit cooldown; provider cooldown shortened to 5s on 429/timeout; non-blocking fan-out semaphores (2s timeout, skip provider on timeout).
- `Responses API` dual JSON/SSE parsing in `translateNonStreamToResponses`; queue bypass via direct `processJob`; score floor, cache guard, `isTransientError`, and reasoning migration carried forward.
- Self-hide `watchdog.bat` to prevent console-window flash from `tasklist`/`taskkill`.
- `go.sum` regeneration after `filter-repo` history rewrite.

### Changed
- All model prefix injections gated behind `FREELLM_DEBUG` env var.
- TokDiet bypassed by default.
- Free-model landscape rotated: NVIDIA NIM is now the only verified-free backbone (flagship `nvidia/nemotron-3-ultra-550b-a55b`, TTFT 0.60s); most other free tiers retired, paywalled, or key-gated (see `LANDSCAPE_2026.md` probe table).
- Housekeeping: ignore `rankings_cache.json`; ignore/untrack `pi-lens` generated caches and `node_modules`; dirty-state tracking (Protocol #277, #340).

## [4.5.0] - 2025-05-22
### Added
- Modular Go architecture replacing the legacy Python implementation.
- Highly Stable Proxy Gateway with internal request queueing and worker pools.
- SQLite-backed request persistence for zero-drop connection reliability.
- Embedded Web Dashboard with Chart.js analytics and WebSocket log streaming.
- Health check endpoints (`/health`, `/health/liveness`, `/health/readiness`).
- Side-by-side Model Comparison UI.
- Integrated `freellm` as a submodule for architecture parity.

### Fixed
- Fixed closure capture issues in `cmd/app/main.go` that prevented compilation.
- Resolved missing `/api/providers/health` endpoint for dashboard statistics.
- Improved database migration safety for `cost_saved` column addition.

### Changed
- Transitioned to `modernc.org/sqlite` for pure-Go database functionality.
- Unified API key management for 14+ LLM providers.
- Optimized benchmarking engine for lower memory footprint using goroutines.

## [3.0.0] - 2025-05-21
### Added
- Initial Go port foundations.
- Basic benchmarking engine.
- SQLite schema migration logic.
