# WASM Adapter Sync & Share Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Let a user upload a `.wasm` text-adapter to their account on the sync server, list/delete/share/unshare it, star others' public adapters, and pull one back down into the local app's existing `/text-adapter` import — mirroring the GIF library feature end-to-end, but storing the adapter file on disk instead of as a DB blob.

**Architecture:** New Go files in `cmd/syncserver` (`wasm_guard.go`, `wasm_handlers.go`) plus `Store` methods in `store.go`, following the exact patterns `gifguard.go`/`handlers.go`/`store.go` already use for GIFs. A new migration adds `wasm_adapters`, `wasm_share_history`, `wasm_stars` tables and `users.wasm_quota`. Upload validation instantiates the module with `wazero` (already a dependency) using stub host imports, checks the 7 required exports, and parses/validates `info()` — never calling `configure`/`poll`. The portal (`cmd/syncserver/portal`) and the client settings-ui both get a new "Module WASM" section placed directly under their existing GIF section on the same page/route, built from new card components that mirror the GIF cards but show `name/description/author/version` text instead of a canvas preview. The client's "use this" action downloads the file then POSTs it into the already-existing local `/text-adapter` endpoint — no changes to `app.go`/`wasmsource.go`.

**Tech Stack:** Go (`net/http`, `sqlx`, `wazero`), SQLite via `modernc.org/sqlite`, Vue 3 + `@theme` components, Vite.

**Spec:** `docs/superpowers/specs/2026-12-03-wasm-adapter-sync-design.md`

## Global Constraints

- File storage: the `.wasm` bytes live on disk at `data/wasm-adapters/<user_id>/<id>.wasm`, never as a DB blob (explicit user decision, unlike `gifs.data`).
- `maxWasmBytes = 5 << 20` (5MB), same cap as `maxGifBytes`.
- `wazero` is already a root `go.mod` dependency (`github.com/tetratelabs/wazero v1.12.0`) — do not add a new one.
- Validation never calls `configure()` or `poll()` on an uploaded module — only instantiates it and calls `info()`.
- `adapterInfoRequiredKeys = []string{"name", "description", "author", "version"}`, `adapterInfoMaxFieldLen = 255` — copy these exact values/rules from `wasmsource.go`'s `validateAdapterInfo` (duplicated here on purpose: `cmd/syncserver` is a separate `main` package from root and cannot import it).
- Required exports to check at validation time: `alloc, config_schema, configure, poll, status, log, info` (same 7 as `wasmsource.go`'s `loadWasmAdapter`).
- Migration files are additive only (`003_wasm_adapters.sql` for both `sqlite` and `postgres` dialects) — never edit `001_baseline.sql`.
- Every new user-visible string in `settings-ui` goes through `t()` in `settings-ui/src/i18n.js` with both `vi` and `en` keys.
- GIF schema/API/`app.go`/`wasmsource.go` are not modified by this plan.
- Reuse existing `@theme` components (`Icon`, `Pager`, `PageHeader`, `StarButton`, `confirmDialog`) and existing middleware (`requireAuth`, `requireAdmin`, `withCORS`) — do not reimplement them.

## Review Focus

- Uploading a `.wasm` that is valid WASM but missing one of the 7 required exports (e.g. a plain hand-written module with only `alloc`) must be rejected with 400, not accepted or silently stored. Covered by Task 2's missing-export test.
- Uploading a module whose `info()` returns valid JSON but with a required field empty/missing or a field over 255 chars must be rejected with 400. Covered by Task 2's info-validation tests.
- Uploading past `maxWasmBytes` must be rejected before the body is fully read into memory, not after a successful decode. Covered by Task 2's oversized-file test.
- Deleting a `wasm_adapters` row whose file is missing from disk (already deleted, manual tampering) must not 500 — `DeleteWasmAdapter` must treat a missing file as success once the row delete committed. Covered by Task 1's delete test.
- A non-owner trying to delete/share/unshare/download another user's adapter by id must get 404 (ownership enforced in the `WHERE user_id = ?` clause, same as GIFs), not 403 revealing the row exists. Covered by Task 1 and Task 3's ownership tests.

---

## File Structure

- **Modify** `cmd/syncserver/store.go`: add `WasmAdapterMeta`, `PublicWasmEntry` structs and `Store` methods (list/create/delete/share/unshare/star/public list/admin quota/admin unpublish) for wasm adapters, mirroring the GIF methods already there.
- **Create** `cmd/syncserver/migrations/sqlite/003_wasm_adapters.sql`, `cmd/syncserver/migrations/postgres/003_wasm_adapters.sql`: new tables + `users.wasm_quota` column.
- **Create** `cmd/syncserver/wasm_guard.go`: `validateWasmUpload(ctx, []byte) (map[string]any, error)` — wazero instantiate + export check + `info()` parse, using stub host imports and a 3s timeout.
- **Create** `cmd/syncserver/wasm_storage.go`: `wasmAdaptersDir()`, `wasmAdapterPath(userID, id int64) string`, `saveWasmFile`, `deleteWasmFile` — the disk I/O helpers (kept separate from `wasm_guard.go` so validation and storage stay independently testable).
- **Create** `cmd/syncserver/wasm_handlers.go`: HTTP handlers for `/me/wasm-adapters*`, `/public/wasm*`, mirroring `handlers.go`'s GIF handlers.
- **Modify** `cmd/syncserver/handlers.go`: extend `dispatchAdminUsersSub`'s `switch` with a `"wasm-quota"` PATCH case calling a new `handleAdminSetWasmQuota`; add a `"wasm"` DELETE case dispatch point reusing the existing `/admin/public/` pattern (new route registered in `main.go`, see below).
- **Modify** `cmd/syncserver/main.go`: register `/me/wasm-adapters`, `/me/wasm-adapters/`, `/public/wasm`, `/public/wasm/`, `/admin/wasm/` routes next to the existing GIF ones; add `dispatchMyWasmAdaptersRoot`.
- **Create** `cmd/syncserver/portal/src/components/WasmCard.vue`: the shared card (name/description/author·version, public/private badge, star button, share/unshare/delete buttons) used by both portal views.
- **Modify** `cmd/syncserver/portal/src/views/LibraryView.vue`: add the "Module WASM" section below the existing GIF grid, with its own dropzone, quota chip and `WasmCard` grid.
- **Modify** `cmd/syncserver/portal/src/views/GalleryView.vue`: add the public WASM section below the existing public GIF section.
- **Modify** `settings-ui/src/account.js`: add `pullWasmToLocal(path)` next to `pullToWidget`.
- **Modify** `settings-ui/src/i18n.js`: add new `vi`/`en` keys for the WASM library section.
- **Modify** `settings-ui/src/views/LibraryView.vue`: add the "Module WASM" section below the existing GIF grid, reusing the new strings and `pullWasmToLocal`.

---

### Task 1: Store layer — `wasm_adapters` schema + CRUD/share/star methods

**Files:**
- Create: `cmd/syncserver/migrations/sqlite/003_wasm_adapters.sql`
- Create: `cmd/syncserver/migrations/postgres/003_wasm_adapters.sql`
- Modify: `cmd/syncserver/store.go`
- Test: `cmd/syncserver/store_wasm_test.go`

**Interfaces:**
- Consumes: existing `Store` type, `s.db *sqlx.DB`, `s.driver string`, `now(driver string) string`, `isUniqueViolation(err) bool`, `ErrNotFound`, `ErrDuplicate`, `ErrQuota` (all already in `store.go`).
- Produces (used by Task 3+):
  - `type WasmAdapterMeta struct { ID int64; IsPublic bool; Slug, Name, Description, Author, Version, Tags string; SizeBytes int64; CreatedAt, UpdatedAt string; Stars int64 }` (`db`/`json` tags mirroring `GifMeta`).
  - `type PublicWasmEntry struct { Slug, Username, Name, Description, Author, Version, Tags, UpdatedAt string; Stars int64; Starred bool }` (mirrors `PublicEntry`).
  - `const defaultWasmQuota = 3`
  - `func (s *Store) CreateWasmAdapter(userID int64, path string, sizeBytes int64, info map[string]any) (id int64, err error)` — enforces `user.WasmQuota` like `CreateGif` enforces `GifQuota`; reads `name/description/author/version` out of `info` (already validated by Task 2 before this is called).
  - `func (s *Store) ListWasmAdapters(userID int64, limit, offset int) ([]WasmAdapterMeta, int64, error)`
  - `func (s *Store) GetWasmAdapterPath(userID, id int64) (path string, err error)` — `ErrNotFound` if not owned.
  - `func (s *Store) DeleteWasmAdapter(userID, id int64) (path string, err error)` — deletes `wasm_share_history`/`wasm_stars`/`wasm_adapters` rows in one transaction like `DeleteGif`, returns the file path (caller deletes the file after commit, never before).
  - `func (s *Store) ShareWasmAdapter(userID, id int64, slug string) error` — unlike `ShareGif`, name/description/author/version come from upload-time `info()`, not from the share call, so this only sets `is_public`/`slug`/`updated_at` and logs `wasm_share_history`.
  - `func (s *Store) UnshareWasmAdapter(userID, id int64) error`
  - `func (s *Store) SetWasmStar(userID int64, slug string, on bool) (stars int64, starred bool, err error)`
  - `func (s *Store) GetPublicWasmPath(slug string) (path string, err error)`
  - `func (s *Store) ListPublicWasm(viewerID int64, limit, offset int, q string) ([]PublicWasmEntry, int64, error)` — `q` filters over `name`/`description`/`tags` (no `user` filter needed for v1; add only if a task later needs it).
  - `func (s *Store) SetWasmQuota(userID int64, quota int64) error`
  - `func (s *Store) AdminUnpublishWasm(slug string) error`
  - `User.WasmQuota int64 \`db:"wasm_quota"\`` field added to the existing `User` struct.

- [ ] **Step 1: Write the migration files**

`cmd/syncserver/migrations/sqlite/003_wasm_adapters.sql`:
```sql
ALTER TABLE users ADD COLUMN wasm_quota INTEGER NOT NULL DEFAULT 3;

CREATE TABLE IF NOT EXISTS wasm_adapters (
	id          INTEGER PRIMARY KEY AUTOINCREMENT,
	user_id     INTEGER NOT NULL REFERENCES users(id),
	path        TEXT NOT NULL,
	size_bytes  INTEGER NOT NULL,
	name        TEXT,
	description TEXT,
	author      TEXT,
	version     TEXT,
	tags        TEXT,
	is_public   INTEGER NOT NULL DEFAULT 0,
	slug        TEXT UNIQUE,
	created_at  TEXT NOT NULL DEFAULT (datetime('now')),
	updated_at  TEXT NOT NULL DEFAULT (datetime('now'))
);
CREATE TABLE IF NOT EXISTS wasm_share_history (
	id          INTEGER PRIMARY KEY AUTOINCREMENT,
	user_id     INTEGER NOT NULL REFERENCES users(id),
	adapter_id  INTEGER NOT NULL REFERENCES wasm_adapters(id),
	slug        TEXT NOT NULL,
	shared_at   TEXT NOT NULL DEFAULT (datetime('now')),
	unshared_at TEXT
);
CREATE TABLE IF NOT EXISTS wasm_stars (
	user_id    INTEGER NOT NULL REFERENCES users(id),
	adapter_id INTEGER NOT NULL REFERENCES wasm_adapters(id),
	created_at TEXT NOT NULL DEFAULT (datetime('now')),
	PRIMARY KEY (user_id, adapter_id)
);
CREATE INDEX IF NOT EXISTS idx_wasm_stars_adapter ON wasm_stars(adapter_id);
```

Write the `postgres` equivalent (check `migrations/postgres/001_baseline.sql` for the dialect's exact `SERIAL`/`TIMESTAMPTZ`/`ADD COLUMN` syntax already used there and match it — do not guess, copy that file's conventions).

- [ ] **Step 2: Run the migration up on a scratch DB to verify it applies cleanly**

Run: `go test ./cmd/syncserver/... -run TestMigrate -v` (uses whatever existing migration test harness `migrate_test.go` provides — read that file first to call it the way it expects).
Expected: PASS, new tables show up in `schema_migrations`.

- [ ] **Step 3: Write failing store tests**

```go
func TestCreateWasmAdapter_EnforcesQuota(t *testing.T) { /* create defaultWasmQuota+1 adapters for one user, expect ErrQuota on the last */ }
func TestListWasmAdapters_OwnerOnly(t *testing.T) { /* two users, each lists only their own, total matches */ }
func TestDeleteWasmAdapter_NotOwner(t *testing.T) { /* user B deleting user A's id returns ErrNotFound, row survives */ }
func TestDeleteWasmAdapter_ReturnsPathForCleanup(t *testing.T) { /* path returned matches what CreateWasmAdapter was given */ }
func TestShareWasmAdapter_SetsPublicAndLogsHistory(t *testing.T) { /* share then check wasm_share_history has 1 row with unshared_at NULL */ }
func TestUnshareWasmAdapter_ClosesHistoryRow(t *testing.T) { /* share then unshare, history row's unshared_at is set */ }
func TestSetWasmStar_TogglesAndCounts(t *testing.T) { /* star, check stars=1 starred=true; unstar, check stars=0 */ }
func TestListPublicWasm_FiltersByQ(t *testing.T) { /* two public adapters, q matching only one name, total=1 */ }
func TestSetWasmQuota_NotFound(t *testing.T) { /* unknown user id returns ErrNotFound */ }
```

Use the same test DB setup helper the existing `gif_ops_test.go`/`stars_test.go` use (read one of those first for the exact pattern: in-memory sqlite, `testfixtures_test.go` helpers if any).

- [ ] **Step 4: Run tests to verify they fail**

Run: `go test ./cmd/syncserver/... -run TestCreateWasmAdapter -v`
Expected: FAIL (`undefined: Store.CreateWasmAdapter` etc.)

- [ ] **Step 5: Implement the struct fields and `Store` methods in `store.go`**

Mirror `CreateGif`/`ListGifs`/`DeleteGif`/`ShareGif`/`UnshareGif`/`SetStar`/`GetPublicBySlug`/`ListPublic`/`SetGifQuota` line-for-line, swapping table/column names (`gifs`→`wasm_adapters`, `gif_id`→`adapter_id`, `gif_stars`→`wasm_stars`, `share_history`→`wasm_share_history`, `gif_quota`→`wasm_quota`). `CreateWasmAdapter` takes `info map[string]any` and reads `info["name"].(string)` etc. (already guaranteed present by Task 2's validation) into the `name/description/author/version` columns — these are never updated on re-list, only set once at creation (per spec, "snapshot at upload time").

- [ ] **Step 6: Run tests to verify they pass**

Run: `go test ./cmd/syncserver/... -run TestCreateWasmAdapter -run TestListWasmAdapters -run TestDeleteWasmAdapter -run TestShareWasmAdapter -run TestUnshareWasmAdapter -run TestSetWasmStar -run TestListPublicWasm -run TestSetWasmQuota -v`
Expected: PASS

- [ ] **Step 7: Commit**

```bash
git add cmd/syncserver/migrations cmd/syncserver/store.go cmd/syncserver/store_wasm_test.go
git commit -m "feat(syncserver): thêm schema và store layer cho wasm adapter theo tài khoản"
```

---

### Task 2: Upload validation — `wasm_guard.go` + disk storage helpers

**Files:**
- Create: `cmd/syncserver/wasm_guard.go`
- Create: `cmd/syncserver/wasm_storage.go`
- Test: `cmd/syncserver/wasm_guard_test.go`

**Interfaces:**
- Consumes: `github.com/tetratelabs/wazero`, `github.com/tetratelabs/wazero/api` (already in `go.mod`).
- Produces (used by Task 3):
  - `const maxWasmBytes int64 = 5 << 20`
  - `var errWasmTooLarge = httpErr{"wasm qua nang (toi da 5MB)"}` and similar `httpErr` values for missing-file/invalid-module/missing-export/invalid-info — reuse the existing `httpErr` type from `handlers.go`.
  - `func validateWasmUpload(ctx context.Context, wasmBytes []byte) (map[string]any, error)` — returns the parsed, validated `info()` map (with at least `name/description/author/version` string keys) or an error naming which check failed.
  - `func wasmAdaptersDir() string` — resolves to `data/wasm-adapters` relative to the server's working directory (same base as `DB_DSN`'s `data/ancol-ani.db` default — read `main.go`'s `envOr` pattern and put this under the same `data/` root, not hardcoded elsewhere).
  - `func saveWasmFile(userID, id int64, data []byte) (path string, err error)` — writes to `wasmAdaptersDir()/<userID>/<id>.wasm`, creating parent dirs with `os.MkdirAll(..., 0o755)`; returns the path to store in the DB row.
  - `func deleteWasmFile(path string) error` — `os.Remove`, but returns `nil` (not an error) when the file is already gone (`os.IsNotExist`).

- [ ] **Step 1: Write failing validation tests**

Build (or vendor as test fixtures) at least these tiny WASM modules as test data — either reuse the existing `build/bin/test-adapter.wasm`/`error-adapter.wasm` fixtures mentioned in `docs/WASM-ADAPTER.md` by copying them into `cmd/syncserver/testdata/`, or write minimal WAT inline compiled at test time if a WAT-to-wasm tool is available; if neither is practical, hand-write the byte sequences as a last resort. Check `build/bin/*.wasm` exist first and reuse them — do not reinvent fixtures that already exist.

```go
func TestValidateWasmUpload_Valid(t *testing.T) { /* test-adapter.wasm fixture -> no error, info has all 4 required keys */ }
func TestValidateWasmUpload_MissingExport(t *testing.T) { /* a wasm module lacking e.g. "log" -> error mentions "log" */ }
func TestValidateWasmUpload_InfoMissingRequiredField(t *testing.T) { /* fixture whose info() omits "author" -> error */ }
func TestValidateWasmUpload_InfoFieldTooLong(t *testing.T) { /* fixture whose info() has a 300-char description -> error */ }
func TestValidateWasmUpload_NotWasm(t *testing.T) { /* random bytes -> error, no panic */ }
func TestSaveAndDeleteWasmFile_RoundTrip(t *testing.T) { /* save then read back same bytes; delete then delete-again is a no-op, not an error */ }
```

- [ ] **Step 2: Run tests to verify they fail**

Run: `go test ./cmd/syncserver/... -run TestValidateWasmUpload -run TestSaveAndDeleteWasmFile -v`
Expected: FAIL (`undefined: validateWasmUpload` etc.)

- [ ] **Step 3: Implement `wasm_guard.go`**

Copy the structure of `wasmsource.go`'s `loadWasmAdapter` + `validateAdapterInfo` (lines ~423-539 there): `wazero.NewRuntime(ctx)`, register a host module `"env"` with two stub functions —
`http_fetch` (always returns packed `(0,0)`, i.e. `api.GoModuleFunc` that pushes `uint64(0)` onto the stack, never touches the network) and `random_seed` (returns a fixed constant, e.g. `uint64(1)` — determinism is fine here, this call path never runs `poll`/`configure` so the value is never observed) — then `rt.Instantiate(ctx, wasmBytes)`, check the same 7 exports are non-nil, call `info()` via the module's own `alloc`-backed read (same `packed`/`readString` helpers, redefined locally in this file since `cmd/syncserver` can't import root's `wasmsource.go`), then run the same `adapterInfoRequiredKeys`/`adapterInfoMaxFieldLen` checks as `validateAdapterInfo`. Wrap the whole instantiate+info call in `context.WithTimeout(ctx, 3*time.Second)`. Always `rt.Close(ctx)` via `defer`, even on error paths.

- [ ] **Step 4: Implement `wasm_storage.go`**

Straightforward `os.MkdirAll`/`os.WriteFile`/`os.ReadFile`/`os.Remove` wrappers per the signatures above.

- [ ] **Step 5: Run tests to verify they pass**

Run: `go test ./cmd/syncserver/... -run TestValidateWasmUpload -run TestSaveAndDeleteWasmFile -v`
Expected: PASS

- [ ] **Step 6: Commit**

```bash
git add cmd/syncserver/wasm_guard.go cmd/syncserver/wasm_storage.go cmd/syncserver/wasm_guard_test.go cmd/syncserver/testdata
git commit -m "feat(syncserver): validate wasm adapter bang wazero truoc khi luu"
```

---

### Task 3: HTTP handlers + routing — `/me/wasm-adapters*`, `/public/wasm*`, admin

**Files:**
- Create: `cmd/syncserver/wasm_handlers.go`
- Modify: `cmd/syncserver/handlers.go` (extend `dispatchAdminUsersSub`)
- Modify: `cmd/syncserver/main.go` (register routes, add `dispatchMyWasmAdaptersRoot`)
- Test: `cmd/syncserver/wasm_handlers_test.go`

**Interfaces:**
- Consumes: Task 1's `Store` methods, Task 2's `validateWasmUpload`/`saveWasmFile`/`deleteWasmFile`/`maxWasmBytes`, existing `requireAuth`/`requireAdmin`/`withCORS`/`parsePagination`/`randomHex`/`clientIP` from `auth.go`/`handlers.go`/`main.go`.
- Produces (used by Task 5/6/7 — this is the HTTP contract the frontends call):
  - `GET /me/wasm-adapters?page=&pageSize=` → `{items: WasmAdapterMeta[], total, page, pageSize}` (auth required)
  - `POST /me/wasm-adapters` (multipart field `wasm`) → `{id}` or 400/409 (quota) (auth required)
  - `GET /me/wasm-adapters/{id}/file` → raw `.wasm` bytes, `Content-Type: application/wasm` (auth required, owner only)
  - `DELETE /me/wasm-adapters/{id}` → 204 (auth required, owner only)
  - `POST /me/wasm-adapters/{id}/share` → `{slug}` (auth required, owner only, no body needed — name/description/author/version already known from upload)
  - `POST /me/wasm-adapters/{id}/unshare` → 204 (auth required, owner only)
  - `GET /public/wasm?q=&page=&pageSize=` → `{items: PublicWasmEntry[], total, page, pageSize}` (auth required for the viewer's `starred` flag, same as `/public` today)
  - `GET /public/wasm/{slug}` → raw `.wasm` bytes
  - `POST /public/wasm/{slug}/star` / `DELETE /public/wasm/{slug}/star` → `{stars, starred}`
  - `PATCH /admin/users/{id}/wasm-quota` body `{"quota": n}` → 204 or 400 (0-50 range, mirrors `handleAdminSetQuota`)
  - `DELETE /admin/wasm/{slug}` → 204 (admin only)

- [ ] **Step 1: Write failing handler tests**

```go
func TestHandleCreateWasmAdapter_RejectsInvalidModule(t *testing.T) { /* POST random bytes, expect 400 */ }
func TestHandleCreateWasmAdapter_RejectsOverQuota(t *testing.T) { /* defaultWasmQuota+1 uploads, last gets 409 */ }
func TestHandleListWasmAdapters_Paginated(t *testing.T) { /* create 3, pageSize=2, check total=3 len(items)=2 */ }
func TestHandleGetWasmAdapterFile_NotOwner(t *testing.T) { /* user B GET user A's id -> 404 */ }
func TestHandleDeleteWasmAdapter_RemovesFileFromDisk(t *testing.T) { /* delete then os.Stat(path) is NotExist */ }
func TestHandleShareThenPublicList_ShowsItem(t *testing.T) { /* share, then unauthenticated-equivalent GET /public/wasm shows it with the snapshot name */ }
func TestHandlePublicWasmStar_TogglesAndReturnsCount(t *testing.T) { /* POST star, DELETE star */ }
func TestHandleAdminSetWasmQuota_OutOfRange(t *testing.T) { /* quota=51 -> 400 */ }
func TestHandleAdminUnpublishWasm_RequiresAdmin(t *testing.T) { /* non-admin -> 403/404 per requireAdmin's existing behavior */ }
```

Follow the exact test-server bootstrap pattern `handlers_test.go`/`gif_ops_test.go` already use (fresh `httptest.NewServer`/`newTestServer` helper — read one existing `_test.go` in this package first for the helper name).

- [ ] **Step 2: Run tests to verify they fail**

Run: `go test ./cmd/syncserver/... -run TestHandleCreateWasmAdapter -run TestHandleListWasmAdapters -run TestHandleGetWasmAdapterFile -run TestHandleDeleteWasmAdapter -run TestHandleShareThenPublicList -run TestHandlePublicWasmStar -run TestHandleAdminSetWasmQuota -run TestHandleAdminUnpublishWasm -v`
Expected: FAIL (handlers undefined / 404 on unregistered routes)

- [ ] **Step 3: Implement `wasm_handlers.go`**

Mirror `handleListGifs`/`handleCreateGif`/`dispatchMyGifsSub`/`handleDeleteGif`/`handleGetGifImage`/`handleShareGif`/`handleUnshareGif`/`handlePublicList`/`handlePublicItem` structurally. `handleCreateWasmAdapter` reads the multipart `wasm` field with `http.MaxBytesReader(nil, r.Body, maxWasmBytes)`, calls `validateWasmUpload`, then `saveWasmFile`, then `s.store.CreateWasmAdapter` — on any failure after `saveWasmFile` succeeded, call `deleteWasmFile` to avoid an orphaned file (the DB insert is the last step, so a failure there is the only cleanup case). `dispatchMyWasmAdaptersSub` mirrors `dispatchMyGifsSub`'s path-parsing (`/me/wasm-adapters/{id}` + optional `/{action}`). `handlePublicWasmItem` mirrors `handlePublicItem`'s `/public/wasm/{slug}` + `/star` suffix split.

- [ ] **Step 4: Extend `dispatchAdminUsersSub` in `handlers.go`**

Add one case: `case action == "wasm-quota" && r.Method == http.MethodPatch: s.handleAdminSetWasmQuota(w, r, id)`, and implement `handleAdminSetWasmQuota` in `wasm_handlers.go` mirroring `handleAdminSetQuota` exactly but calling `s.store.SetWasmQuota`.

- [ ] **Step 5: Register routes in `main.go`**

Add next to the existing GIF block:
```go
mux.HandleFunc("/me/wasm-adapters", s.withCORS(s.dispatchMyWasmAdaptersRoot))
mux.HandleFunc("/me/wasm-adapters/", s.withCORS(s.requireAuth(s.dispatchMyWasmAdaptersSub)))
mux.HandleFunc("/public/wasm", s.withCORS(s.requireAuth(s.handlePublicWasmList)))
mux.HandleFunc("/public/wasm/", s.withCORS(s.requireAuth(s.handlePublicWasmItem)))
mux.HandleFunc("/admin/wasm/", s.withCORS(s.requireAdmin(s.handleAdminUnpublishWasm)))
```
and `dispatchMyWasmAdaptersRoot` mirroring `dispatchMyGifsRoot`. Note `/public/wasm` must be registered before relying on Go's `net/http` longest-prefix match with the existing `/public/` and `/public` handlers not swallowing it — register it as its own exact-and-prefix pair exactly like the GIF ones already coexist with nothing else on `/public*`, so no conflict exists; double check by running the full test suite in Step 6.

- [ ] **Step 6: Run full package tests**

Run: `go test ./cmd/syncserver/... -v`
Expected: PASS (new tests plus all pre-existing GIF tests still green — this step also guards against a route-registration regression on `/public`)

- [ ] **Step 7: Commit**

```bash
git add cmd/syncserver/wasm_handlers.go cmd/syncserver/handlers.go cmd/syncserver/main.go cmd/syncserver/wasm_handlers_test.go
git commit -m "feat(syncserver): them API /me/wasm-adapters, /public/wasm va admin wasm-quota"
```

---

### Task 4: Portal UI — shared WasmCard + Library/Gallery sections

**Files:**
- Create: `cmd/syncserver/portal/src/components/WasmCard.vue`
- Modify: `cmd/syncserver/portal/src/views/LibraryView.vue`
- Modify: `cmd/syncserver/portal/src/views/GalleryView.vue`

**Interfaces:**
- Consumes: Task 3's HTTP contract via the existing `api()` helper from `portal/src/api.js`; existing `@theme` components `Icon`, `Pager`, `PageHeader`, `StarButton`; existing `confirmDialog` from `@theme/modal.js`; `errMsg`, `tagList`, `PAGE_SIZE` from `api.js`.
- Produces: `WasmCard.vue` props `{ item, mine: boolean }` (`mine` toggles owner actions vs. public star-only actions), emits `share`, `unshare`, `remove`, `star` events — consumed by both views' `v-for`.

- [ ] **Step 1: Build `WasmCard.vue`**

Props: `item` (one `WasmAdapterMeta`/`PublicWasmEntry`-shaped object), `mine` (Boolean). Template: badge (công khai/riêng tư, only when `mine`), bold `item.name`, `item.description` (small, truncated), `item.author · v{{item.version}}` line, tags via `tagList`, `StarButton` (`readonly` only when NOT `mine`, matching `GifCard`'s existing `StarButton` usage pattern in `LibraryView.vue`/`GalleryView.vue`), and the owner action row (`Chia sẻ`/`Gỡ chia sẻ` + xoá) only when `mine`, emitting the events listed above instead of calling `api()` itself (keeps `WasmCard` presentation-only, parent views own the network calls — same separation the current inline GIF card markup doesn't have, but worth doing here since this card is shared by 2 views).

- [ ] **Step 2: Add the WASM section to `LibraryView.vue`**

Below the existing GIF grid/`<Pager>`, add: a second `PageHeader` (or a plain `<h2>` sub-heading, whichever matches the page's existing visual rhythm once you look at the render), its own `quota-chip` using `session.me?.wasmQuota`, its own dropzone (`accept=".wasm"`, calling a new local `uploadWasm(file)` that posts to `/me/wasm-adapters` with field `wasm`), its own `items`/`total`/`page` refs (`wasmItems`, `wasmTotal`, `wasmPage`) and `loadWasm(p)` function calling `api('/me/wasm-adapters?...')`, a `v-for` over `wasmItems` rendering `<WasmCard :item="w" mine @share="shareWasm(w)" @unshare="unshareWasm(w)" @remove="removeWasm(w)"/>`, and its own `<Pager>`. `shareWasm`/`unshareWasm`/`removeWasm` call `/me/wasm-adapters/{id}/share|unshare` (POST, no body needed — unlike `share(g)` for GIFs there is no name/tags form) and `DELETE /me/wasm-adapters/{id}`.

- [ ] **Step 3: Add the WASM section to `GalleryView.vue`**

Read the existing public-GIF section in this file first for its exact search/sort/pager wiring, then add an equivalent block below it: `api('/public/wasm?q=...')`, `<WasmCard :item="w" :mine="false" @star="toggleWasmStar(w)"/>`, `toggleWasmStar` doing `POST`/`DELETE /public/wasm/{slug}/star` depending on `w.starred`.

- [ ] **Step 4: Manual verification**

Run: `cd cmd/syncserver/portal && npm run build`, then `go run ./cmd/syncserver` (needs `data/` dir) and open `http://localhost:9090/` and `/gallery` in a browser; upload a real `.wasm` fixture, confirm it lists, shares, shows in gallery, stars, unshares, deletes.
Expected: all steps work with no console errors.

- [ ] **Step 5: Commit**

```bash
git add cmd/syncserver/portal/src/components/WasmCard.vue cmd/syncserver/portal/src/views/LibraryView.vue cmd/syncserver/portal/src/views/GalleryView.vue
git commit -m "feat(portal): hien thi va upload wasm adapter, duoi khoi GIF cung trang"
```

---

### Task 5: Client settings-ui — pull a WASM adapter into the local app

**Files:**
- Modify: `settings-ui/src/account.js`
- Modify: `settings-ui/src/i18n.js`
- Modify: `settings-ui/src/views/LibraryView.vue`

**Interfaces:**
- Consumes: Task 3's HTTP contract via the existing `serverApi` from `account.js`; the local app's existing `POST /text-adapter` (multipart field `wasm`, already implemented in `app.go`, called the same way `WidgetView.vue`'s `pickAdapterFile` already calls it).
- Produces: `account.js` exports `pullWasmToLocal(path)` — no further consumers outside this task.

- [ ] **Step 1: Add `pullWasmToLocal` to `account.js`**

```js
export async function pullWasmToLocal(path) {
    const res = await serverApi(path);
    const form = new FormData();
    form.append('wasm', await res.blob(), 'synced.wasm');
    const up = await fetch('/text-adapter', { method: 'POST', body: form });
    if (!up.ok) throw new Error(await up.text());
}
```

- [ ] **Step 2: Add i18n keys to `i18n.js`**

Add (both `vi` and `en`) at least: `wasmLibraryLabel`, `wasmQuotaFull`, `wasmLibraryEmpty`, `wasmShareBtn`/`wasmUnshareBtn` (or reuse the existing `shareBtn`/`unshareBtn`/`deleteBtn`/`useThis` keys if their Vietnamese wording already fits a WASM module as well as a GIF — check each string's literal text before deciding to add a near-duplicate key).

- [ ] **Step 3: Add the WASM section to `LibraryView.vue`**

Below the existing GIF grid/`<Pager>`: own `wasmItems`/`wasmTotal`/`wasmPage` refs, `loadWasm(p)` calling `serverApi('/me/wasm-adapters?...')`, a dropzone posting to `/me/wasm-adapters`, a card grid (no `GifCanvas` — show `name`/`description`/`author · vVersion` text, badge, `StarButton`) with a single "Dùng cái này" button per card calling `pullWasmToLocal(`/me/wasm-adapters/${w.id}/file`)` then toasting success — do not auto-enable "Tự động" mode (the existing `WidgetView.vue` import flow leaves that to the user too).

- [ ] **Step 4: Manual verification**

Run: `cd settings-ui && npm run build`, `cd widget && npm run build`, then `wails build -s` (check `go env GOPATH` first per `CLAUDE.md`), close any running `ancol-ani.exe`, run the fresh build, open settings, link an account that has a shared WASM adapter on the server, go to `/library`, confirm the WASM section lists it and "Dùng cái này" makes it appear under the adapter list in `WidgetView.vue`'s existing adapter section.
Expected: adapter appears and is selectable/usable exactly like one imported by hand.

- [ ] **Step 5: Commit**

```bash
git checkout -- go.mod widget/package.json.md5 widget/wailsjs
git add settings-ui/src/account.js settings-ui/src/i18n.js settings-ui/src/views/LibraryView.vue
git commit -m "feat(settings-ui): tai wasm adapter tu thu vien tai khoan vao /text-adapter local"
```

---

## Self-Review Notes

- **Spec coverage:** every section of the design doc (§5 schema, §6 API, §7 validation, §8 portal, §9 client, §10 "không đổi") maps to Task 1 (§5), Task 2 (§7), Task 3 (§6 + admin), Task 4 (§8), Task 5 (§9); §10 is enforced by Global Constraints, not a task.
- **Ownership/security:** every mutating/owner-scoped handler test in Task 3 includes a non-owner case (404), matching the design's Anti-goal.
- **Proportion:** task bodies cite exact existing functions/files to mirror instead of writing their full bodies out, since the GIF code they mirror already exists in the repo and is the implementer's reference.
