# TOEIC Vocab WASM Adapter Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Ship a `.wasm` text adapter that shows 300 TOEIC-common English words with Vietnamese meanings on the widget, shuffled to a different order each time the app starts.

**Architecture:** A new Rust `cdylib` crate (`adapters/toeic-vocab/`, `wasm32-unknown-unknown`) implements the adapter ABI from `docs/WASM-ADAPTER.md`: no config, `poll()` returns all 300 `word - nghĩa` lines once (joined by `\n`) then empty forever after. Shuffling needs real entropy the sandbox doesn't have, so the host gains one more import, `env.random_seed() -> i64`, parallel to the existing `env.http_fetch`, that the adapter calls once at first `poll()` to seed a Fisher-Yates shuffle.

**Tech Stack:** Rust (`wasm32-unknown-unknown`, already installed and used by `tests/wasm/http-text-adapter` as a style reference), Go/wazero host (`wasmsource.go`).

**Spec:** This conversation's approved design (no separate spec file — summarized here and in Global Constraints).

## Global Constraints

- Adapter ABI is exactly `docs/WASM-ADAPTER.md`: required exports `alloc`, `config_schema`, `configure`, `poll`, `info`, `status`, `log`; packed(ptr,len) = `(ptr << 32) | len`.
- `info()` required fields `name`, `description`, `author`, `version`, each ≤ 255 chars (`adapterInfoMaxFieldLen`, `wasmsource.go:365`).
- `config_schema()` returns `[]` (no fields needed).
- `poll()` first call returns all 300 lines (`word - nghĩa`, `\n`-joined); every call after returns empty (`len=0`).
- `status()` always `{"state":"ok"}` — adapter never calls the network, nothing to fail.
- `log()` returns `"Đã nạp 300 từ vựng TOEIC"` on the first call only, empty after.
- New host import `env.random_seed() -> i64` returns a real random `int64` from the Go host (`crypto/rand`), no params, following the existing `env.http_fetch` registration pattern in `loadWasmAdapter` (`wasmsource.go:413-421`).
- Exactly 300 word/meaning pairs, no duplicates, shuffled with a Fisher-Yates using the host-provided seed — a different order each app launch, same list within one run (shuffle happens once, cached).
- Don't touch `tests/wasm/` (gitignored, unrelated fixtures) — new crate lives at `adapters/toeic-vocab/`, committed to git like any other source.
- Don't bump `VERSION`/`wails.json`/`CHANGELOG.md` — this isn't a release, just a new adapter + a small host capability.

## Review Focus

- Odd-length or empty word list edge case: 300 must be an even sanity-checked count with no blank line in the middle (a stray `\n\n` would show as an empty rotating line on the widget).
- Host import failure mode: if `random_seed` import is missing/renamed, `Instantiate` must fail the same clear way `alloc` missing already does (`wasmsource.go:462-466`), not a silent trap deep inside `poll()`.
- Repeated `poll()` calls after the first: must return `len=0` every time, never re-emit the list (that would loop the widget's rotation back to item 1 forever instead of other manually-typed/adapter behavior being "nothing new").
- `status()`/`log()` must never trap even if called before the first `poll()` (app actually calls `status`/`log` right after every `poll`, per `runWasmAdapterLoop`, `wasmsource.go:783-785`) — first-call-only state must be tracked safely.
- `info()` field lengths: `name`/`description`/`author`/`version` must each stay ≤ 255 chars or `importWasmAdapter`'s `validateAdapterInfo` rejects the whole file (`wasmsource.go:515-517`).

---

## Task 1: Host import `env.random_seed`

**Files:**
- Modify: `wasmsource.go` (add `hostRandomSeed`, register it in `loadWasmAdapter`)
- Modify: `docs/WASM-ADAPTER.md` (document the new host import)

**Interfaces:**
- Produces: `env.random_seed() -> i64` callable from any adapter, returning a random `int64` (any bit pattern, including negative) each call.

- [ ] **Step 1: Implement `hostRandomSeed(ctx context.Context, mod api.Module, stack []uint64)` in `wasmsource.go`, next to `hostHTTPFetch`**

Signature matches `hostHTTPFetch`'s `api.GoModuleFunc` shape but takes no params. Use `crypto/rand.Read` on 8 bytes, convert to `int64` via `binary.LittleEndian.Uint64`, write it to `stack[0]`. On a `crypto/rand` error (should not happen in practice), fall back to `time.Now().UnixNano()` so the call never traps.

- [ ] **Step 2: Register the import in `loadWasmAdapter`'s `NewHostModuleBuilder("env")` chain (`wasmsource.go:413-421`)**

Add a second `NewFunctionBuilder()...Export("random_seed")` call in the same builder chain, `WithGoModuleFunction` with no param types and `[]api.ValueType{api.ValueTypeI64}` as the result type.

- [ ] **Step 3: Build the host to confirm it still compiles**

Run: `go build ./...`
Expected: no errors.

- [ ] **Step 4: Document the import in `docs/WASM-ADAPTER.md`**

Add a short paragraph under "Host import" alongside `http_fetch`, same format: signature, what it returns, that it never fails/traps (always returns a value).

- [ ] **Step 5: Commit**

```bash
git add wasmsource.go docs/WASM-ADAPTER.md
git commit -m "feat(desktop): thêm host import env.random_seed cho wasm adapter"
```

## Task 2: TOEIC vocab list + Rust adapter crate

**Files:**
- Create: `adapters/toeic-vocab/Cargo.toml`
- Create: `adapters/toeic-vocab/src/words.rs` (the 300 `(&str, &str)` pairs)
- Create: `adapters/toeic-vocab/src/lib.rs` (ABI implementation)
- Create: `adapters/toeic-vocab/README.md` (what it is, how to build, how to import)

**Interfaces:**
- Consumes: `env.random_seed() -> i64` from Task 1 (`extern "C" { fn random_seed() -> i64; }`, same `#[link(wasm_import_module = "env")]` pattern as `http_fetch` in `tests/wasm/http-text-adapter/src/lib.rs:16-19`).
- Produces: the compiled `adapters/toeic-vocab/target/wasm32-unknown-unknown/release/toeic_vocab.wasm`, importable via the app's existing `POST /text-adapter`.

- [ ] **Step 1: Write `Cargo.toml`**

Same shape as `tests/wasm/http-text-adapter/Cargo.toml` (`[lib] crate-type = ["cdylib"]`, `panic = "abort"`, `opt-level = "s"`), package name `toeic-vocab`, version `1.0.0`.

- [ ] **Step 2: Write `src/words.rs`: `pub const WORDS: [(&str, &str); 300] = [...]`**

300 distinct `(english_word, vietnamese_meaning)` pairs, common in TOEIC ~600-level material (business, office, meetings, travel, finance everyday vocabulary). No duplicate English words. No blank entries.

- [ ] **Step 3: Write `alloc`, `leak_packed`, `read_packed` in `src/lib.rs`**

Copy verbatim from `tests/wasm/http-text-adapter/src/lib.rs:21-45` (`leak_packed`, `read_packed`, `alloc`) — identical memory convention, no changes needed.

- [ ] **Step 4: Write `config_schema() -> u64` returning `leak_packed("[]".to_string())`**

- [ ] **Step 5: Write `configure(_ptr: u32, _len: u32)` as a no-op**

- [ ] **Step 6: Write shuffle state + `poll() -> u64`**

Module-level `static mut POLLED_ONCE: bool = false;`. On first call: build the `word - meaning` lines from `words::WORDS`, Fisher-Yates shuffle the 300 indices using a seed obtained via `unsafe { random_seed() }` fed into a small xorshift64 PRNG (no external crate — `rand` doesn't cross-compile cleanly to bare `wasm32-unknown-unknown` without extra feature flags, and a 300-element xorshift shuffle needs no crypto quality), join shuffled lines with `\n`, set `POLLED_ONCE = true`, return `leak_packed(joined)`. Every call after: return `0`.

- [ ] **Step 7: Write `info() -> u64`**

`leak_packed(r#"{"name":"Từ vựng TOEIC 600","description":"300 từ vựng tiếng Anh thông dụng kèm nghĩa tiếng Việt, mục tiêu TOEIC 600, thứ tự xáo trộn mỗi lần mở app","author":"<tên bạn muốn hiện>","version":"1.0.0"}"#.to_string())` — ask for the exact `author` string before writing this line if not already decided.

- [ ] **Step 8: Write `status() -> u64`**

Always `leak_packed(r#"{"state":"ok"}"#.to_string())`.

- [ ] **Step 9: Write `log() -> u64`**

Module-level `static mut LOGGED_ONCE: bool = false;`. First call: set true, return `leak_packed("Đã nạp 300 từ vựng TOEIC".to_string())`. Every call after: return `0`.

- [ ] **Step 10: Build the crate**

Run: `cd adapters/toeic-vocab && cargo build --release --target wasm32-unknown-unknown`
Expected: builds cleanly, produces `target/wasm32-unknown-unknown/release/toeic_vocab.wasm`.

- [ ] **Step 11: Write `README.md`**: what the adapter does, the build command from Step 10, and that the resulting `.wasm` is imported via the app's Settings page (Text adapter screen) or `POST /text-adapter`.

- [ ] **Step 12: Commit**

```bash
git add adapters/toeic-vocab
git commit -m "feat(desktop): thêm wasm adapter từ vựng TOEIC 600 tự xáo trộn"
```

## Task 3: End-to-end verification against the real host

**Files:**
- None created/modified — this task only runs things.

**Interfaces:**
- Consumes: Task 1's `env.random_seed`, Task 2's compiled `.wasm`.

- [ ] **Step 1: Copy the compiled wasm next to the other example adapters for manual testing**

Run: `cp adapters/toeic-vocab/target/wasm32-unknown-unknown/release/toeic_vocab.wasm build/bin/toeic-vocab.wasm`

- [ ] **Step 2: Write a throwaway Go program (not committed) that calls `loadWasmAdapter` on the file and prints `info()`, `config_schema()`, two calls to `poll()`, `status()`, `log()`**

Put it in the session scratchpad, not the repo (this is a manual check, not a permanent test). Use `loadWasmAdapter` from `wasmsource.go` directly (same package, or copy the handful of lines needed) with a `context.Background()`.

- [ ] **Step 3: Run it and verify:**

Expected: `info()` has all 4 required fields non-empty and ≤255 chars; `config_schema()` is `[]`; first `poll()` returns 300 non-empty lines each containing `" - "`; second `poll()` returns empty; `status()` is `{"state":"ok"}`; `log()` on first call is non-empty, second call empty.

- [ ] **Step 4: Run it a second time (fresh process) and confirm the first `poll()`'s line order differs from the first run's**

This is the actual proof the shuffle uses a real changing seed, not a fixed one.

- [ ] **Step 5: Delete the throwaway Go program; it was never committed**
