# Design — Đồng bộ & chia sẻ WASM adapter theo tài khoản (mirror mô hình GIF)

## 1. Ý định & vì sao

WASM text-adapter (`docs/WASM-ADAPTER.md`) hiện là tính năng **hoàn toàn local**:
import qua `POST /text-adapter` vào app desktop, không có cách nào đưa 1
adapter lên tài khoản để máy khác (hoặc người khác) dùng lại. GIF đã có đủ
chuỗi account-ownership + chia sẻ công khai (`docs/BA-sync-share.md`); việc
này nhân bản đúng chuỗi đó cho WASM adapter, với 1 khác biệt do người dùng
chọn: **lưu file trên đĩa, không lưu BLOB trong DB** (khác GIF).

## 2. Goals / Non-goals / Anti-goals

**Goals**
- G1: User đăng nhập 1 tài khoản, upload adapter `.wasm` lên server, xem
  được danh sách adapter của mình trên nhiều máy (như GIF).
- G2: Chia sẻ công khai 1 adapter qua slug, có star, có lịch sử share/unshare
  (y hệt GIF).
- G3: Admin quản lý được (gỡ public, set quota) y hệt GIF.
- G4: Client (settings-ui, trang `/library`) tải 1 adapter từ thư viện tài
  khoản về rồi tự nạp vào app desktop qua `/text-adapter` local đã có sẵn.
- G5: File `.wasm` lưu trên đĩa server (`data/wasm-adapters/`), DB chỉ giữ
  metadata + đường dẫn.
- G6: Mọi adapter upload lên server được xác thực bằng wazero (đủ export,
  `info()` hợp lệ) trước khi chấp nhận — không chấp nhận file rác.

**Non-goals (ngoài scope đợt này)**
- Không chạy thử `poll()/configure()` trên server (không cần, không an toàn
  để chạy logic người khác viết ngoài lúc kiểm tra export).
- Không tự động đồng bộ 2 chiều (push lên khi đổi local) — chỉ kéo về theo
  yêu cầu, giống GIF hiện tại.
- Không giới hạn/duyệt nội dung public (giống non-goal của GIF).
- Không thêm cơ chế sandbox mạng/CPU timeout khi validate ngoài những gì
  wazero + Go context đã có.

**Anti-goals**
- Không lưu file `.wasm` ngoài `data/` (đi theo đúng khu vực dữ liệu server
  đã định, không rải file ra nơi khác).
- Không cho 1 request thiếu token sửa/xoá adapter của người khác.
- Không chấp nhận file thiếu export bắt buộc hoặc `info()` sai định dạng lên
  thư viện công khai.

## 3. Constraints

- Monorepo 1 `go.mod` ở root — `wazero` đã là dependency sẵn
  (`github.com/tetratelabs/wazero v1.12.0`), dùng lại, không thêm gói mới.
- Schema đổi bằng migration mới (`003_wasm_adapters.sql`, số tiếp theo sau
  file hiện có), **không sửa** file migration đã ship.
- Giữ đúng pattern binding theo user hiện có: JWT + revoke qua `sessions`,
  `requireAuth`/`requireAdmin` middleware tái dùng nguyên, không viết lại.
- Portal + client settings-ui đều Vue 3 + theo theme dùng chung (`theme/`) —
  UI mới phải dùng component có sẵn (`Icon`, `Pager`, `PageHeader`,
  `StarButton`, `confirmDialog`), không tự vẽ lại.

## 4. Approaches đã xét

Chỉ có 1 hướng hợp lý cho tổng thể (mirror GIF, đã được chốt), điểm còn phải
chọn là **lưu trữ** và **cách validate**:

| | Lưu BLOB trong DB (như GIF) | **Lưu file trên đĩa (đã chọn)** |
|---|---|---|
| Ưu | Không cần quản lý thư mục, backup DB là đủ | Không phình DB, dễ `ls`/debug, nhất quán với cách client lưu adapter cục bộ (`%AppData%\ancol-ani\adapters\<id>\adapter.wasm`) |
| Nhược | DB phình nhanh hơn | Backup phải chụp cả DB + `data/wasm-adapters/`, cần dọn file khi xoá row (transaction không bọc được I/O đĩa) |

Người dùng đã chọn lưu file — lý do khớp với constraint "không ai lưu BLOB
trong DB" nên không cần bàn lại.

Validate lúc upload:
- **A. Không validate gì, tin tưởng client** — loại, vi phạm G6 lẫn Anti-goal
  (không hợp lệ vẫn vào được thư viện công khai, làm hỏng mọi máy kéo về).
- **B. Validate bằng cách parse thủ công WASM section (tên export)** — loại,
  trùng việc wazero đã làm đúng và kỹ hơn, dễ sai.
- **C. Dùng wazero instantiate thật, check export + gọi `info()` lấy
  metadata, KHÔNG gọi `configure/poll`** (đã chọn) — tái dùng gần như 100%
  logic `loadWasmAdapter`/`validateAdapterInfo` đã có trong `wasmsource.go`,
  chỉ cần đăng ký host import `env.http_fetch`/`env.random_seed` dạng stub
  (trả `(0,0)`/giá trị ngẫu nhiên vô hại, không bao giờ thực thi mạng) để
  instantiate không bị thiếu import.

## 5. Mô hình dữ liệu (migration `003_wasm_adapters.sql`)

```sql
ALTER TABLE users ADD COLUMN wasm_quota INTEGER NOT NULL DEFAULT 3;

CREATE TABLE wasm_adapters (
  id          INTEGER PRIMARY KEY AUTOINCREMENT, -- SERIAL ở postgres
  user_id     INTEGER NOT NULL REFERENCES users(id),
  path        TEXT NOT NULL,      -- đường dẫn tương đối trong data/wasm-adapters/
  size_bytes  INTEGER NOT NULL,
  name        TEXT,               -- từ info().name lúc upload (snapshot, không tự cập nhật)
  description TEXT,
  author      TEXT,
  version     TEXT,
  tags        TEXT,
  is_public   INTEGER NOT NULL DEFAULT 0,
  slug        TEXT UNIQUE,
  created_at  TEXT NOT NULL DEFAULT (datetime('now')),
  updated_at  TEXT NOT NULL DEFAULT (datetime('now'))
);

CREATE TABLE wasm_share_history (
  id          INTEGER PRIMARY KEY AUTOINCREMENT,
  user_id     INTEGER NOT NULL REFERENCES users(id),
  adapter_id  INTEGER NOT NULL REFERENCES wasm_adapters(id),
  slug        TEXT NOT NULL,
  shared_at   TEXT NOT NULL DEFAULT (datetime('now')),
  unshared_at TEXT
);

CREATE TABLE wasm_stars (
  user_id    INTEGER NOT NULL REFERENCES users(id),
  adapter_id INTEGER NOT NULL REFERENCES wasm_adapters(id),
  created_at TEXT NOT NULL DEFAULT (datetime('now')),
  PRIMARY KEY (user_id, adapter_id)
);
CREATE INDEX idx_wasm_stars_adapter ON wasm_stars(adapter_id);
```

`name/description/author/version` là **snapshot lúc upload** từ `info()` của
adapter (không đọc lại file mỗi lần list) — giữ y hệt cách GIF snapshot
`name/tags` lúc share, chỉ khác GIF không có 4 field này nên phải tự nhập,
còn WASM tự lấy được từ `info()`.

File trên đĩa: `data/wasm-adapters/<user_id>/<id>.wasm`, ghi bằng
`os.WriteFile` sau khi validate qua, xoá bằng `os.Remove` trong cùng hàm
`DeleteWasmAdapter` (xoá row trước, xoá file sau — row biến mất là nguồn sự
thật; file mồ côi do crash giữa 2 bước được chấp nhận là non-goal dọn rác).

## 6. API (file mới `wasm_handlers.go`, mirror `handlers.go`)

| Method | Path | Auth | Mô tả |
|---|---|---|---|
| GET | `/me/wasm-adapters` | user | Danh sách adapter của mình (phân trang, không kèm data) |
| POST | `/me/wasm-adapters` | user | Upload `.wasm` (multipart field `wasm`), validate bằng wazero, 403 quota đầy |
| GET | `/me/wasm-adapters/{id}/file` | user | Tải file `.wasm` của chính mình |
| DELETE | `/me/wasm-adapters/{id}` | user | Xoá row + file |
| POST | `/me/wasm-adapters/{id}/share` | user | Set public, sinh slug, ghi `wasm_share_history` |
| POST | `/me/wasm-adapters/{id}/unshare` | user | Gỡ public, set `unshared_at` |
| GET | `/public/wasm` | không | Danh sách public (phân trang, lọc theo tên/tag, sort, giống `ListPublic`) |
| GET | `/public/wasm/{slug}` | không | Tải file `.wasm` theo slug |
| POST | `/public/wasm/{slug}/star` | user | Toggle star |
| PATCH | `/admin/users/{id}/wasm-quota` | admin | Đổi quota |
| DELETE | `/admin/wasm/{slug}` | admin | Gỡ public bất kỳ |

Giới hạn: `maxWasmBytes = 5 << 20` (bằng `maxGifBytes`, đủ cho adapter thật,
chỉnh sau nếu cần). Body đọc qua `http.MaxBytesReader` như GIF.

## 7. Validate khi upload (`wasm_guard.go`, mirror `gifguard.go`)

1. Giới hạn `maxWasmBytes` trước khi đọc hết vào RAM.
2. `wazero.NewRuntime` + instantiate với 2 host import stub
   (`env.http_fetch` trả `(0,0)`, `env.random_seed` trả 1 số cố định) —
   **không dùng runtime thật của `wasmsource.go`** (tách biệt tiến trình
   client/server, không import package `main` của root vào `cmd/syncserver`).
3. Check đủ 6 export bắt buộc (`alloc, config_schema, configure, poll,
   status, log`) + `info` tồn tại, gọi `info()` lấy JSON, validate 4 field
   bắt buộc + giới hạn 255 ký tự/field — **copy logic** từ
   `loadWasmAdapter`/`validateAdapterInfo` (duplicate code có chủ đích, 2
   process khác nhau, không đáng tách package chung cho ~40 dòng).
4. Sai bất kỳ bước nào → 400, không ghi file, không tạo row.
5. Timeout validate: `context.WithTimeout` 3s (adapter lỗi vô hạn loop ngay
   trong `info()` là bất thường, cắt sớm) — mirror cách `toolRequestTimeout`
   bọc request khác trong file này.

## 8. Portal (`cmd/syncserver/portal`)

- `LibraryView.vue`: thêm 1 khối **"Module WASM"** ngay dưới khối GIF hiện
  có, cùng page, cùng bố cục (dropzone upload riêng, quota chip riêng, grid
  card riêng) — tái dùng `PageHeader`/`Pager`/`StarButton`/`confirmDialog`,
  không dùng `GifImage`: card hiển thị `name` (bold), `description` (dòng
  nhỏ), `author · vVersion`, badge công khai/riêng tư, nút Share/Unshare/Xoá
  giống hệt layout GIF card.
- `GalleryView.vue`: thêm khối public WASM dưới khối GIF public, đọc
  `/public/wasm`, nút star dùng `StarButton` (không readonly).
- File mới `portal/src/components/WasmCard.vue` nếu card lặp lại ở cả 2 view
  (tránh copy-paste JSX giữa Library/Gallery) — quyết định cụ thể để lúc
  code, không ảnh hưởng API/DB.

## 9. Client settings-ui

- `src/views/LibraryView.vue` (route `/library`): thêm khối WASM dưới khối
  GIF, cùng cấu trúc card như portal. Nút "Dùng cái này" (1 nút, không có
  2 biến thể normal/hover như GIF):
  1. `GET {server}/me/wasm-adapters/{id}/file` (hoặc `/public/wasm/{slug}`
     nếu đang ở tab public) lấy blob `.wasm`.
  2. `POST` blob đó vào `/text-adapter` **local** (multipart field `wasm`,
     endpoint đã có sẵn trong `app.go`) — y hệt luồng import tay hiện tại ở
     `WidgetView.vue` (`pickAdapterFile`).
  3. Toast thành công, không tự bật "Tự động" (người dùng tự chọn như khi
     import tay) — không đổi hành vi `app.go`.
- `src/account.js`: thêm hàm `pullWasmToLocal(path)` cạnh `pullToWidget` đã
  có, dùng chung cơ chế gọi `serverApi`.
- `src/i18n.js`: thêm key `vi`/`en` cho toàn bộ chữ mới (label, toast, confirm)
  theo đúng rule project.

## 10. Việc KHÔNG đổi

- `app.go`/`wasmsource.go`/`/text-adapter*` local: không sửa gì — client chỉ
  gọi lại endpoint đã có, server (`cmd/syncserver`) không nhúng/chạy
  `wasmsource.go` của root.
- Không đổi schema/API GIF hiện có.

## 11. Thứ tự build gợi ý (chi tiết hoá ở plan)

1. Migration + `store.go` (CRUD wasm_adapters, quota, share, star) + test.
2. `wasm_guard.go` (validate) + test (file hợp lệ, thiếu export, info sai,
   quá cỡ).
3. `wasm_handlers.go` + đăng ký route trong `main.go`/router + test handler.
4. Admin quota/unpublish endpoint + test.
5. Portal: `LibraryView.vue` + `GalleryView.vue` + `WasmCard.vue` (nếu cần).
6. Client settings-ui: `LibraryView.vue` + `account.js` + `i18n.js`.
7. Build thủ công toàn luồng (upload → share → gallery → pull về client →
   `/text-adapter` nhận đúng) trước khi báo xong.
