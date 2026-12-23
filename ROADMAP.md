# Roadmap: FreeLLM (Go Edition)

## Milestone 11: Go Core & Data Layer
- [x] Initialize Go module and project structure.
- [x] Port SQLite database schema and persistence layer to Go.
- [x] Implement Go-native configuration management.

## Milestone 12: Benchmarking Engine (Go)
- [x] Implement async benchmarking logic for major providers.
- [x] Port "Smart Cache" and circuit breaker logic to Go.
- [x] Support dynamic model discovery (GitHub, HF, etc.) in Go.

## Milestone 13: Highly Stable Gateway (Go)
- [x] Implement OpenAI-compatible proxy server.
- [x] Build the request queueing and buffering system to prevent connection drops.
- [x] Implement intelligent rotation and fallback logic in Go.
- [x] Implement request persistence for restart survival.
- [x] Implement request prioritization and HighPriQueue.

## Milestone 14: Native UI & Tray (Go)
- [x] Implement Go-native system tray icon and menu.
- [x] Port dashboards to embedded web-based UI (v3.2.0+).
- [x] Implement real-time log streaming via WebSockets.
- [x] Implement Model Comparison and Quick Query.
- [ ] Implement native Settings GUI (beyond YAML editor).

## Milestone 15: Verification & Deployment
- [x] Full end-to-end integration testing of the Go implementation logic.
- [x] Native Windows build tags for platform-specific logic.
- [ ] Automated CI/CD for single-binary releases. Implemented file-only 2026-12-21 (reported, needs healthy-shell workflow run): `.github/workflows/ci.yml` with required `build` + `test-ui` jobs, informational `test-proxy-known-red` (pre-existing FAIL) + `fmt-informational` (pre-existing drift); re-pointed file-only 2026-12-23: `test-proxy-known-red` replaced by required `test-proxy` after the verified 2026-12-22 green run (`fmt-informational` stays informational); checkbox stays unchecked until a green run.

## Milestone 16: Tier-1 Parity-First Audit (file-only, 2026-12-21)
- [ ] Dead tray anchors: `#monitoring-tab`, `#protocol-tab`, `#execution-tab`, `#status-tab`, `#engine-logs-tab` have no matching divs (9 tabs only) — add surfaces or retarget + null-guard `showTab`. Implemented file-only 2026-12-21 (reported, needs serve check): retargeted to live tabs + `showTab` null guard; zero dead anchors in Go code by search.
- [ ] Dead proxy-root tray links (`open_interface`, `open_quick_query` → `/` 404s) — point at real route/tab. Implemented file-only 2026-12-21 (reported, needs serve check): both now open `http://localhost:8080#query-tab`.
- [ ] Orphaned gateway routes with no UI: `GET /api/sessions`, `/.well-known/agent-card`, `/a2a`, `/a2a/agents` — surface or document. Implemented file-only 2026-12-21 (reported, needs serve check): System tab (10th tab) with real links + `refreshSystem()` live counts + POST-only `/a2a` note; docs URL fetch approval-blocked, labeled unverified in UI.
- [x] No `sitemap.xml` in tree — closed file-only 2026-12-22 (reported, needs serve check): added `internal/ui/static/sitemap.xml` (14 locs: `/`, 10 tab fragments, `/static/js/app.js`, `/static/css/style.css`); served via existing `staticFS` + `/` fallback (`server.go:67-94`), `go:embed static/*` picks it up with no code change.
- [ ] Live crawl + Muse.ai sweep still blocked (needs healthy shell + Robert go-ahead).

## Portfolio snapshot — 2026-12-21 shell-free verification (refreshed file-only; checkboxes still need healthy-shell runs)
- Scope: single Go project (no submodules initialized; `IDEAS.md` present with Tier-3 long-horizon items).
- Verified: Edge `:9222/json/list` 200 with Muse tab `https://muse.ai/`; dashboard `/` 404; proxy `/health` 401 (master-key gate); secrets sweep hits only `HANDOFF.md` pattern list; `go.mod` has no `replace` for tray fork; route manifest lives in `internal/ui/server.go:71-84` + `internal/proxy/server.go:302-379`.
- Tier 1 file-complete (reported, needs build/serve check): `transform.Parse` delegation (`mapping.go`), provider-override map + seeding (`server.go`/`main.go`), `ConfigureRedis` (`server.go`/`manager.go`), 5s `Drain` on Quit (`main.go`).
- Tier 2 file-complete (reported, needs test/serve check): `ConfigPath` injection + `TestHandleConfigFileRoundTrip`/`TestHandleConfigMethodGuard405` (`server_test.go`, 15 `Test` funcs), `handleLogs` `?limit=` + DESC-to-ASC reverse, 405 guards incl `handleConfig`.

## Portfolio snapshot — 2026-12-21 file-only advance (reported, needs healthy-shell build/test/serve check)
- Implemented file-only: `TransformResponseBody` routes anthropic + mistral/mistralai through `transform.Parse` (`mapping.go`), gemini stays local (no `FromGemini` in `internal/transform`); `UIServer.ConfigPath` injection + `SetConfigPath`/`configPath()` with `handleConfig` using it (`internal/ui/server.go`); `handleLogs` `?limit=` (default 200, 1-1000) with ASC reverse preserved.
- Verified: Edge `:9222/json/list` 200 with Muse tab `id 74D3612A354D4A8FD9E3AC311F4C9DA7`; dashboard `GET :8080/` 404; no `sitemap.xml` in-tree; high-risk secret patterns hit only `HANDOFF.md` pattern list.
- Still open (needs healthy shell + Robert): `go build ./...`, `go test ./internal/ui/`, `go test ./internal/proxy/` (pre-existing FAIL), gofmt, git/submodule sync, full route crawl, Muse.ai sweep, commit/push.

## Portfolio snapshot — 2026-12-22 shell-free verification (verified vs reported; checkboxes still need healthy-shell runs)
- Verified live shell-free: Edge `GET :9222/json/list` 200 with Muse tab `id C77D49B413F3215864274AF14F43EDBA` (`url: https://muse.ai/`); proxy `GET :4000/health/liveness` 200 `I'm alive!`; `GET :4000/health/readiness` 200 `{"status":"healthy","db":"Not connected"}`; dashboard `GET :8080/` 404 (down). No CDP drive, no Muse.ai send, tabs untouched.
- Reported (read/search, live-unverified): Tier 1 file-complete — `transform.Parse` delegation (`mapping.go:71-90`, gemini local, no `FromGemini`); provider-override map + startup + `WatchConfig` seeding; `ConfigureRedis` (`server.go`/`manager.go`); 5s `Drain` on Quit. Tier 2 file-complete — 15 `Test` funcs, `ConfigPath` injection, `handleLogs` `?limit=` + ASC reverse, 405 guards, 10 tabs incl Providers+System, `showTab` null-guard, map-normalize. Tier 3 warm via `IDEAS.md` only.
- Unknown (needs healthy shell + Robert): `go build/test`, gofmt, git/submodule sync, full route crawl with listeners, Muse.ai sweep, commit/push.

## Portfolio snapshot — 2026-12-22 manifest closeout (verified vs reported; checkboxes still need healthy-shell runs)
- Verified live shell-free: Edge `:9222/json/list` 200 with Muse tab `id C77D49B413F3215864274AF14F43EDBA`; proxy liveness 200, readiness 200 `healthy/db Not connected`; `GET :4000/health` 401 (master-key gate); `GET :4000/a2a/agents` 405; dashboard `:8080/`, `/static/js/app.js`, `/api/rankings` 404 (down). No CDP drive, no Muse.ai send, tabs untouched.
- Verified by read/search (reported, live-unverified): UI 14 handlers (`server.go:71-84`) + `/` + `/static/`; proxy 11-route shape (`server.go:302-379`); tray retargets live-only (`main.go:951-983,1061-1065`); zero dead anchors in `cmd/app/main.go`; `showTab` null-guard (`app.js:44-52`); no `sitemap.xml` in tree.
- Unknown (needs healthy shell + Robert): `go build/test`, gofmt, git/submodule sync, full CDP crawl with listeners, Muse.ai sweep, commit/push.

## Portfolio snapshot — 2026-12-22 all-green shell run (verified; commit held for Robert)
- Verified shell (escalated path, clock `2026-12-22T04:39:55-05:00`): `go build ./...` EXIT 0; `go test -count=1 ./internal/ui/` ok (0.194s); `go test -count=1 ./internal/proxy/` ok (0.430s); `go test -count=1 ./internal/transform/` ok; `go vet` ui/proxy/transform clean; `gofmt -l` 32 files (pre-existing drift, informational per CI). Proxy suite green — CI `test-proxy-known-red` leg is now stale and needs re-pointing.
- Verified live: Edge `:9222/json/list` 200 with Muse tab `id C77D49B413F3215864274AF14F43EDBA` (`title: Chat — Bobbi`, `url: https://muse.ai/thread/841f6c0d-2015-4b6a-8c8f-d60831b05252`); proxy liveness/readiness 200, `/health` + `/v1/models` 401 (gate by design), `/api/sessions` + agent-card 404, `/a2a/agents` 405; dashboard `:8080/` + `/api/rankings` + `/static/js/app.js` 404 (down). GET-only crawl, no POSTs; no CDP listeners attachable from this session; no Muse.ai send (needs Robert go-ahead + 2-model consensus), tabs untouched.
- Blocked (needs Robert): `git submodule status` fatals (`no submodule mapping for third_party/LLMLingua`; `.gitmodules` maps only `freellm_repo`, path absent); tree mixes this lane's queue with others' scope + 16 untracked of mixed provenance — commit/push held, nothing staged. No version bump (no release directed).

## Portfolio snapshot — 2026-12-22 Tier-1/Tier-2 closeout (verified vs reported; no version bump)
- Verified live shell-free: Edge `:9222/json/list` 200 with Muse tab `id C77D49B413F3215864274AF14F43EDBA` (`Chat — Bobbi`); proxy liveness 200 `I'm alive!`, readiness 200 `healthy/db Not connected`; `GET :4000/health` + `/v1/models` 401 (gate by design); `/api/sessions` + agent-card 404; `/a2a/agents` 405; dashboard `:8080/` + `/api/logs?limit=5` + `/api/metrics` + `/api/providers/health` + `/static/js/app.js` 404 (down). No CDP drive, no Muse.ai send, tabs untouched.
- Verified by read/search (reported, live-unverified): transform `Parse` openai/anthropic/mistral, no `FromGemini`; `mapping.go` anthropic+mistral via `Parse`, gemini local; provider overrides first with `SetProviderURL`/`ConfigureRedis`/`Drain`; `handleLogs` `?limit=` + ASC reverse; `handleConfig` 405; 10 tabs + `showTab` guard + map-normalize + `refreshSystem` fallback; tray live-only; `go.mod` no `replace`; secrets only `HANDOFF.md` pattern list.
- Unknown: `go build/test`, gofmt, `git fetch/pull`, submodule sync, full crawl, Muse.ai sweep, commit/push.

## Portfolio snapshot — 2026-12-22 shell-retry closeout (verified vs reported; no commit)
- Verified live shell-free fresh: Edge `:9222/json/list` 200 (cache hit); proxy liveness 200 + readiness 200; dashboard `:8080/` + `/api/config` 404 (down). No CDP drive, no Muse.ai send, tabs untouched.
- Verified by read/search (reported, live-unverified): `WatchConfig` seeding/reload + `Drain(5s)` quit; `Providers` + `RedisCfg`; `LogPersistent`/`GetPersistentLogs`; 15 `Test` funcs; CI required vs informational legs; `providers:`/`redis:` examples documented; `go.mod` no `replace`.
- Unknown/blocked (fresh shell retry refused, never started): `go version`/`git status`, `go build/test`, gofmt, `git fetch/pull`, submodule sync, full crawl, Muse.ai sweep, commit/push.

## Portfolio snapshot — 2026-12-22 sitemap closeout (verified vs reported; no commit)
- Verified live shell-free: Edge `:9222/json/list` 200 with Muse tab `id C77D49B413F3215864274AF14F43EDBA` (`Chat — Bobbi`, `https://muse.ai/thread/841f6c0d-2015-4b6a-8c8f-d60831b05252`); proxy liveness 200 `I'm alive!`, readiness 200 `healthy/db Not connected`; `GET :4000/health` 401, `/v1/models` 401, `/api/sessions` 404, `/.well-known/agent-card` 404, `/a2a/agents` 405; dashboard `:8080/` + `/api/rankings` 404 (down). No CDP drive, no Muse.ai send, tabs untouched.
- Implemented file-only (reported, needs serve check): `internal/ui/static/sitemap.xml` with 14 locs; `go:embed static/*` serves it with no code change; Milestone 16 sitemap item now checked file-only.
- Verified by read/search (reported, live-unverified): 10 tabs + `showTab` null-guard + map-normalize + `refreshSystem`; tray retargets live-only; `transform.Parse` delegation (no `FromGemini`); provider overrides + `ConfigureRedis` + 5s `Drain`; `handleLogs` `?limit=` + ASC reverse; `handleConfig` 405; 15 `Test` funcs; `go.mod` no `replace`; secrets only `HANDOFF.md` pattern list.
- Unknown/blocked (no shell retry): `go build/test`, gofmt, `git fetch/pull`, submodule sync, full crawl with listeners, Muse.ai sweep, commit/push.

## Portfolio snapshot — 2026-12-22 loop pass (shell refused, Edge refused, dashboard 404; docs only, no commit)
- Verified live shell-free: `web_fetch GET :9222/json/list` refused (actively refused 10061, Edge CDP unavailable this session); `GET :8080/` 404 (dashboard down); `GET :4000/health/liveness` `network access denied` (proxy unknown this pass). No CDP drive, no Muse.ai send, tabs untouched.
- Verified by read/search (reported, live-unverified): UI 14 handlers (`server.go:71-84`) + `/` + `/static/`; proxy 11-route shape (`server.go:302-379`); `sitemap.xml` 14 locs present; 10 tabs + `showTab` null-guard + map-normalize + `refreshSystem`; tray retargets live-only (`main.go:951-983,1061-1065`), zero dead anchors; `transform.Parse` delegation (no `FromGemini`); provider overrides + `ConfigureRedis` + 5s `Drain`; `handleLogs` `?limit=` + ASC reverse; `handleConfig` 405; `go.mod` no `replace`; `.gitmodules` maps only `freellm_repo`; high-risk secret sweep zero hits; `VERSION.md` 4.6.3.
- Unknown/blocked (no shell retry): `go build/test`, gofmt, `git fetch/pull`, submodule sync, full crawl with listeners, Muse.ai sweep, commit/push.

## Portfolio snapshot — 2026-12-22 loop pass (powershell sandbox down, Edge refused, web_fetch approval-blocked; docs only, no commit)
- Verified (shell-free read/search this pass): single-project scope holds; `freellm_repo` path absent (submodule not initialized); `.gitmodules` maps only `freellm_repo`; `go.mod` no `replace`; UI 14 handlers (`server.go:71-84`) + `/` + `/static/`; proxy routes (`server.go:302-379`); 10 tabs (`index.html:13-22`); `showTab` null-guard (`app.js:44-52`); `sitemap.xml` 14 locs; `SetProviderURL`/`ConfigureRedis`/`Drain` present; `ConfigPath` injection + tests (`server.go:38-56`, `server_test.go:371,401`); `handleLogs` `?limit=` + ASC reverse; `handleConfig` 405; `transform.Parse` delegation with gemini-local comment (`mapping.go:71-93`); tray live-only (`main.go:951-983,1061-1065`); secrets only `HANDOFF.md` pattern list; `VERSION.md` 4.6.3.
- Verified live shell-free: `web_fetch GET :9222/json/list` actively refused 10061 (Edge CDP unavailable); `GET :8080/` + `GET :4000/health/liveness` approval-blocked headless (prior 404/down carried as reported, not verified this pass). No CDP drive, no Muse.ai send, tabs untouched.
- Unknown/blocked: `powershell` sandbox `windows_elevated setup_required` (never started, no retry); `go build/test`, gofmt, `git fetch/pull`, submodule sync, full crawl with listeners, Muse.ai sweep, commit/push. No code, commit, push, deploy, or send — checks could not pass.

## Portfolio snapshot — 2026-12-23 loop pass (shell-free gap closeout; docs only, no commit)
- Verified live shell-free (fresh): Edge `GET :9222/json/list` refused 10061 (CDP unavailable); dashboard `GET :8080/` 404 (down); proxy `GET :4000/health/liveness` 200 `I'm alive!`; `GET :4000/health/readiness` 200 `healthy/db Not connected`. No CDP drive, no Muse.ai send, tabs untouched.
- Verified by read/search (reported, live-unverified): 10 tab buttons + 10 panels (`index.html:13-22`, `:25-157`) incl Providers + System; `showTab` null-guard (`app.js:44-52`); provider map-normalize (`app.js:161-163`); `refreshSystem` fallback (`app.js:289-314`); UI 14 handlers (`server.go:71-84`) + `/` + `/static/`; proxy route shape (`server.go:302-379`); tray live-only (`main.go:951-983,1061-1065`); zero dead anchors in `cmd/app/main.go`; `sitemap.xml` 14 locs present; `transform.Parse` openai/anthropic/mistral (`transform.go:128-143`), `mapping.go:71-93` anthropic+mistral via `Parse`, gemini local; `SetProviderURL`/`ConfigureRedis`/`Drain` (`server.go:205,223,255`); `Config` has `Providers` + `RedisCfg` (`manager.go:12-30`); `handleLogs` `?limit=` + DESC-to-ASC reverse (`server.go:146-177`); `handleConfig` GET/POST + 405 (`:228-245`); 15 `Test` funcs; CI `build` + `test-ui` + `test-proxy` required, `fmt-informational` informational (`ci.yml`); `go.mod` no `replace`; `.gitmodules` maps only `freellm_repo`, path absent; secrets only `HANDOFF.md` pattern list.
- Unknown/blocked: `powershell` sandbox `windows_elevated setup_required` (never started); `go build/test`, gofmt, `git fetch/pull`, submodule sync, full crawl with listeners, Muse.ai sweep/send (needs Robert + 2-model consensus), commit/push. No commit/push — checks could not pass.

## Portfolio snapshot — 2026-12-23 flake confirmed (combined gate red; docs only, no commit)
- 5 proxy runs: FAIL / isolated PASS / FAIL / PASS / combined FAIL — always `TestGatewayQueueing`, routing/fallback always PASS; engine/transform/ui ok. Pre-existing `MaxActive: 50` hardcode race (`server.go:184` vs `:817-820`), no fix without Robert call. `git diff --stat` confirms dirty tree is all pre-existing multi-lane work, nothing staged. Edge `:9222` still refused. Commit leg stopped; checkboxes stay unchecked.

## Portfolio snapshot — 2026-12-23 shell recovered (build green + proxy flaky red; docs only, no commit)
- Clock (verified shell): `2026-12-22T22:30:02-05:00`. `git fetch origin` ok, in sync with `origin/main`; submodule sync terminally blocked (`no submodule mapping for third_party/LLMLingua`, `.gitmodules` maps only absent `freellm_repo`).
- Checks (verified fresh): `go build ./...` EXIT 0; ui ok; transform ok; proxy FAIL — `TestGatewayQueueing` "Job did not reach queue" (routing/fallback PASS); isolated `-run TestGatewayQueueing` passes. Root cause (pre-existing): `NewGateway` hardcodes `MaxActive: 50` (`server.go:184`), test passes 0 to force queueing but `workerLoop` (`:817-820`) still drains — timing race. No code fix (Robert call); commit leg stopped. `go vet` clean; `gofmt -l` 32 files (pre-existing drift, informational).
- Live (verified shell GET-only): Edge `:9222` refused (no CDP listeners, no sweep/send); proxy liveness + readiness 200 `healthy/db Not connected`; dashboard `:8080/` 404 (down, port held by another lane). Full crawl stays blocked.

## Portfolio snapshot — 2026-12-23 loop continuation (shell-free re-verify; docs only, no commit)
- Clock: no shell-free clock source and no loop-start timestamp on record — elapsed against the 29m budget unverifiable; one `muse.powershell` probe this session refused at open (`windows_elevated setup_required`, never started), no retry.
- Verified live shell-free (fresh `web_fetch`): Edge `GET :9222/json/list` refused 10061 (CDP unavailable, no tab context, no drive/send, tabs untouched); proxy `GET :4000/health/liveness` 200 `I'm alive!`; `GET :4000/health/readiness` 200 `healthy/db Not connected`; dashboard `GET :8080/` 404 (down). GET-only, no POSTs.
- Verified by read/search (reported, live-unverified): Tier-1 markers hold — `SetProviderURL` (`server.go:205`), `ConfigureRedis` (`:223`), `Drain` queue-poll + timeout log (`:255-267`), quit drains 5s nil-guarded (`main.go:1156-1162`), `onExit` empty (`:1168`), no `http.Server`/`Shutdown` in `server.go` + `main.go` (intake/SQLite close still open); `mapping.go:71-93` anthropic+mistral via `transform.Parse`, gemini local; `RedisCfg` (`manager.go:12-30`); `go.mod` no `replace`. Tier-2 markers hold — `handleLogs` `?limit=` + DESC-to-ASC reverse (`server.go:146-177`); `handleConfig` GET/POST + 405 (`:228-245`); `ConfigPath` injection + `SetConfigPath` (`:38-56`); 10 tabs + `showTab` guard + `refreshSystem`; `sitemap.xml` present; secrets only `HANDOFF.md` pattern list; `VERSION.md` 4.6.3.
- Unknown/blocked: `go build/test`, gofmt, `git fetch/pull`, submodule sync, full crawl with listeners, Muse.ai sweep/send (needs Robert + 2-model consensus), commit/push. No commit/push — checks could not pass.

## Portfolio snapshot — 2026-12-23 loop continuation (drain seam re-verified file-only; docs only, no commit)
- Clock: no shell-free clock source and no loop-start timestamp on record — elapsed against the 29m budget unverifiable; no new shell retry (prior terminal `windows_elevated setup_required` refusal stands).
- Verified live shell-free (fresh): Edge `GET :9222/json/list` refused 10061 (CDP unavailable, no tab context, no drive/send, tabs untouched); dashboard `:8080/` + proxy `:4000/health/liveness` `web_fetch` approval-blocked headless (prior down/alive carries as reported, nothing re-established).
- Verified by read/search (reported, live-unverified): Tier-1 drain seam unchanged — `Drain` polls both queues with timeout log (`server.go:255-267`), quit drains 5s nil-guarded (`main.go:1156-1162`), `onExit` empty (`:1168`); scoped search finds no `http.Server`/`Shutdown` in `internal/proxy/server.go` + `cmd/app/main.go` (only `Drain`, `Redis.Close`, stream/body closes) — intake close + SQLite close still open, TODO drain checkbox correctly stays unchecked; Tier-1 markers hold — `SetProviderURL`/`ConfigureRedis` (`server.go:205-251`), `mapping.go:71-93` anthropic+mistral via `transform.Parse`, gemini local; Tier-2 markers hold — `handleLogs` `?limit=` + ASC reverse (`server.go:146-177`), `handleConfig` GET/POST + 405 (`:228-245`), 10 tabs + `showTab` guard + `refreshSystem`, tray live-only (`main.go:951-983,1061-1065`); `sitemap.xml` present; secrets only `HANDOFF.md` pattern list; `VERSION.md` 4.6.3.
- Unknown/blocked: `go build/test`, gofmt, `git fetch/pull`, submodule sync, full crawl with listeners, Muse.ai sweep/send (needs Robert + 2-model consensus), commit/push. No commit/push — checks could not pass.
