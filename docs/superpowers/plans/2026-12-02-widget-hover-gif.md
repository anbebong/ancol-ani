# Widget Hover GIF Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** When the mouse hovers over the desktop widget, it shows a second, separately-uploaded GIF; moving the mouse away switches back to the normal GIF immediately. If no hover GIF has been uploaded, nothing changes on hover.

**Architecture:** Mirror the existing single-GIF pattern (`customGifPath`, `/gif`, `/gif/reset`, `gif-changed` event) with a second, parallel slot: `hoverGifPath`, `/gif/hover` (GET/POST), `/gif/hover/reset`, `hover-gif-changed` event. The widget fetches hover availability once (on load and on `hover-gif-changed`) and swaps the canvas source on `mouseenter`/`mouseleave` using the existing `playGif`/`reload` machinery — no new rendering path. Settings UI gets a second copy of the existing upload/preview/reset block, wired to the new routes.

**Tech Stack:** Go (`net/http`, `image/gif` stdlib) for the backend; vanilla JS + `gifuct-js` canvas player for the widget; Vue 3 + existing `GifCanvas.vue`/i18n for settings UI.

**Spec:** This plan's design was agreed in conversation (no separate design doc file): hover swaps to a second uploaded GIF; mouse-leave switches back immediately; with no hover GIF uploaded, hovering does nothing.

## Global Constraints

- Tên kỹ thuật/route mới viết thường, theo đúng style hiện có (`/gif`, `/gif/reset`) — không đổi route cũ.
- Dùng lại `sanitizeGif` và `maxGifBytes` (5MB) đã có cho `/gif` — không tạo giới hạn riêng cho hover.
- Mọi chữ hiển thị trong `settings-ui` đi qua `t()`, thêm key cho cả `vi` và `en` (CLAUDE.md).
- GIF trong `settings-ui` luôn vẽ bằng canvas (`GifCanvas.vue`), không dùng `<img>` (CLAUDE.md).
- Xác nhận dùng `confirmDialog` (`theme/modal.js`), không `window.confirm` (CLAUDE.md).
- Không hardcode port; mọi fetch trong `settings-ui` dùng URL tương đối (nó đã chạy trên `localhost:<port>` của chính server) — khớp cách `WidgetView.vue` gọi `/gif` hiện tại.
- Build xong phải tự tắt `ancol-ani.exe` trước khi build lại, không tự mở lại app sau build (CLAUDE.md) — chỉ áp dụng ở bước build thủ công cuối, không phải mỗi task.

## Review Focus

- **Chưa từng upload hover GIF**: `GET /gif/hover` phải trả 404 rõ ràng (không phải 200 với body rỗng/lỗi), để widget phân biệt được "chưa có" với "có nhưng lỗi".
- **Upload hover GIF hỏng/sai định dạng**: phải bị `sanitizeGif` chặn và trả lỗi rõ, giống `/gif` hiện tại — không được lưu file hỏng vào `hoverGifPath()`.
- **Rê chuột ra-vào liên tục (nhiều lần nhanh)**: mỗi lần `mouseenter`/`mouseleave` gọi `reload()` phải dừng player cũ (`stopCurrent()`) trước khi tạo player mới, không được chồng nhiều `setTimeout` loop cùng vẽ lên 1 canvas.
- **Xoá hover GIF (reset) trong khi đang hover widget**: sau khi reset, lần `mouseenter` tiếp theo không còn hover GIF để hiện — phải tự rơi về hành vi "giữ nguyên GIF thường" thay vì cố tải file đã bị xoá.
- **Settings UI mở nhiều tab/nhiều lần Áp dụng hover liên tiếp**: preview phải luôn phản ánh đúng file vừa chọn/vừa áp dụng (cùng cơ chế `previewKey`/`reloadPreview` đã có cho GIF thường), không hiện nhầm ảnh cũ.

---

## File Structure

- Modify `app.go`: thêm `hoverGifPath()`, 3 route mới (`GET/POST /gif/hover`, `POST /gif/hover/reset`) trong `startLocalServer`.
- Modify `widget/index.html`: thêm logic `hoverAvailable`, listener `mouseenter`/`mouseleave` trên `#stage-wrap`, listener event `hover-gif-changed`.
- Modify `settings-ui/src/views/WidgetView.vue`: thêm khối "GIF khi hover" (state, `loadHoverPreview`/`pickHover`/`applyHover`/`resetHover`), thêm template tương ứng.
- Modify `settings-ui/src/i18n.js`: thêm key mới cho khối hover, `vi` + `en`.

## Task 1: Backend — hover GIF storage + routes

**Files:**
- Modify: `app.go` (gần `customGifPath()` ~dòng 317, và trong `startLocalServer` gần route `/gif`/`/gif/reset` ~dòng 786-985)

**Interfaces:**
- Produces: `hoverGifPath() string` — đường dẫn file `hover.gif` trong `appDataDir()`.
- Produces: route `GET /gif/hover` → `200 image/gif` nếu file tồn tại, **`404`** nếu không (không fallback về GIF thường, không trả `defaultGif`).
- Produces: route `POST /gif/hover` (multipart field `gif`) → sanitize qua `sanitizeGif`, giới hạn `maxGifBytes`, lưu `hoverGifPath()`, emit event `hover-gif-changed` (payload rỗng, giống `gif-changed`).
- Produces: route `POST /gif/hover/reset` → `os.Remove(hoverGifPath())`, emit `hover-gif-changed`.
- Consumes: `sanitizeGif(raw []byte) ([]byte, error)`, `maxGifBytes`, `appDataDir() string`, `runtime.EventsEmit(ctx, name, payload)` — đều đã có trong `app.go`.

Không có test Go tự động cho task này: toàn bộ route GIF hiện có (`/gif`, `/gif/reset`) cũng không có test — closure bắt `ctx` thật của Wails runtime, `runtime.EventsEmit` không chạy được ngoài app thật. Theo đúng pattern đã có, task này xác minh bằng build + kiểm tra thủ công ở Task 3 (chạy app, dùng DevTools/curl gọi thử route).

- [ ] **Step 1: Thêm `hoverGifPath()` trong `app.go`, ngay sau `customGifPath()`**

```go
// hoverGifPath returns where the hover-state GIF is stored, parallel to
// customGifPath() — empty/missing means no hover GIF has been uploaded.
func hoverGifPath() string {
	return filepath.Join(appDataDir(), "hover.gif")
}
```

- [ ] **Step 2: Thêm route `/gif/hover` (GET/POST) trong `startLocalServer`, ngay sau route `/gif` (sau dòng đóng `})` của `mux.HandleFunc("/gif", ...)`)**

Mô phỏng đúng cấu trúc route `/gif` đã có (đọc multipart, `sanitizeGif`, `os.WriteFile`, emit event) nhưng dùng `hoverGifPath()` và event `hover-gif-changed`; nhánh GET: nếu không đọc được file thì `http.Error(w, "khong co gif hover", http.StatusNotFound)` thay vì ghi `defaultGif`.

- [ ] **Step 3: Thêm route `/gif/hover/reset` trong `startLocalServer`, ngay sau route `/gif/reset` đã có**

```go
mux.HandleFunc("/gif/hover/reset", func(w http.ResponseWriter, r *http.Request) {
	os.Remove(hoverGifPath())
	runtime.EventsEmit(ctx, "hover-gif-changed", "")
})
```

- [ ] **Step 4: Build thử**

Run: `go build ./...`
Expected: không lỗi.

- [ ] **Step 5: Commit**

```bash
git add app.go
git commit -m "feat(desktop): thêm route /gif/hover và /gif/hover/reset cho GIF khi hover"
```

## Task 2: Widget — swap GIF on hover

**Files:**
- Modify: `widget/index.html`

**Interfaces:**
- Consumes: `playGif(canvas, url)` từ `./src/gifPlayer.js` (không đổi) — trả về hàm `stop()`.
- Consumes: route `GET /gif/hover` (Task 1) — dùng để biết có hover GIF hay không (status 200 vs 404), và để tải khi hover thật.
- Consumes: event `hover-gif-changed` (Task 1, qua `window.runtime.EventsOn`).

- [ ] **Step 1: Thêm biến trạng thái và hàm kiểm tra hover GIF có tồn tại không, ngay dưới khối `const canvas = ...; let stopCurrent = null;` đã có**

```js
let hoverAvailable = false;
async function refreshHoverAvailable() {
    try {
        const r = await fetch(base + '/gif/hover', { method: 'HEAD', cache: 'no-store' });
        hoverAvailable = r.ok;
    } catch {
        hoverAvailable = false;
    }
}
```

Lưu ý: Task 1 chỉ bắt buộc `GET` phải phân biệt 200/404; `HEAD` trên Go's `net/http` tự trả cùng status/headers như `GET` nhưng bỏ body (hành vi mặc định của `http.ResponseWriter` khi method là HEAD) — không cần thêm code riêng cho HEAD ở backend.

- [ ] **Step 2: Gọi `refreshHoverAvailable()` lúc load và khi có event, ngay sau khối `window.runtime.EventsOn('gif-changed', reload); reload();` đã có**

```js
window.runtime.EventsOn('hover-gif-changed', refreshHoverAvailable);
refreshHoverAvailable();
```

- [ ] **Step 3: Gắn `mouseenter`/`mouseleave` trên `#stage-wrap`, cùng khối với listener `contextmenu` đã có**

```js
function switchTo(url) {
    if (stopCurrent) stopCurrent();
    stopCurrent = playGif(canvas, url);
}
const stageWrap = document.getElementById('stage-wrap');
stageWrap.addEventListener('mouseenter', () => {
    if (hoverAvailable) switchTo(base + '/gif/hover?t=' + Date.now());
});
stageWrap.addEventListener('mouseleave', () => {
    switchTo(base + '/gif?t=' + Date.now());
});
```

`reload()` (đã có) có thể viết lại gọi `switchTo(base + '/gif?t=' + Date.now())` để dùng chung logic dừng-player-cũ, nhưng không bắt buộc — giữ `reload()` như cũ cũng chấp nhận được, miễn `switchTo` tồn tại và hai listener trên dùng nó.

- [ ] **Step 4: Build và kiểm tra thủ công**

Tự tắt `ancol-ani.exe` (widget + settings) nếu đang chạy, rồi: `cd widget && npm run build`, sau đó build lại toàn bộ theo Task 3 (vì cần cả settings-ui để upload hover GIF mới kiểm tra được). Không chạy riêng bước này — gộp kiểm tra thủ công vào cuối Task 3.

- [ ] **Step 5: Commit**

```bash
git add widget/index.html
git commit -m "feat(desktop): widget đổi sang GIF hover khi rê chuột vào"
```

## Task 3: Settings UI — upload/preview/reset GIF hover

**Files:**
- Modify: `settings-ui/src/views/WidgetView.vue`
- Modify: `settings-ui/src/i18n.js`

**Interfaces:**
- Consumes: route `GET/POST /gif/hover`, `POST /gif/hover/reset` (Task 1).
- Consumes: component `GifCanvas` (đã import trong `WidgetView.vue`), `confirmDialog`, `toast`/`toastError`, `t()` (đã có trong file).

- [ ] **Step 1: Thêm key i18n cho khối hover trong `settings-ui/src/i18n.js`, cạnh các key GIF hiện có (`toastGifChanged`, `toastGifReset`, `confirmReset`, `resetSubmit`, `errGifOnly`, `confirmApply`, `errPickFile`, `uploadSubmit`), cho cả `vi` và `en`**

Các key cần: `hoverGifTitle`, `hoverGifHint` (giải thích "chưa upload thì giữ nguyên GIF thường khi hover"), `toastHoverGifChanged`, `toastHoverGifReset`, `confirmHoverReset`, `confirmHoverApply`. Nội dung tiếng Việt/tiếng Anh do người viết code tự đặt, ngắn gọn, nhất quán giọng văn với các key GIF hiện có trong cùng file.

- [ ] **Step 2: Thêm state và hàm xử lý hover GIF trong `<script setup>` của `WidgetView.vue`, ngay sau khối "---------- GIF on the widget ----------" đã có (biến `previewKey`, `loadPreview`, `fileInput`, `chosen`, `pick`, `apply`, `reset`)**

Nhân bản đúng các biến/hàm đó cho hover, đặt tên hậu tố `Hover`: `hoverPreviewKey`, `loadHoverPreview` (gọi `/gif/hover` khi không có file đang chọn), `hoverFileInput`, `chosenHover`, `pickHover`, `applyHover` (POST `/gif/hover`, dùng `t('confirmHoverApply')`/`t('toastHoverGifChanged')`), `resetHover` (POST `/gif/hover/reset`, dùng `t('confirmHoverReset')`/`t('toastHoverGifReset')`). `loadHoverPreview` phải tự xử lý trường hợp chưa có file (fetch 404) bằng cách trả về `null`/báo "chưa có" cho `GifCanvas` thay vì ném lỗi làm vỡ UI — theo đúng cách `GifCanvas` đang được gọi hiện tại cho xử lý lỗi tải ảnh (xem cách `loadPreview`/`GifCanvas` hiện dùng trong template).

- [ ] **Step 3: Thêm khối template cho GIF hover, ngay sau khối template GIF thường (nút Chọn file/Áp dụng/Đặt lại + `GifCanvas`)**

Nhân bản cấu trúc HTML/khối GIF hiện có, đổi các biến sang hậu tố `Hover` và nhãn hiển thị sang `t('hoverGifTitle')`/`t('hoverGifHint')`.

- [ ] **Step 4: Build toàn bộ và kiểm tra thủ công trong app thật**

Người thực thi (không phải agent, theo CLAUDE.md — tự tắt `ancol-ani.exe` trước khi build, không tự mở lại sau):
1. `cd settings-ui && npm run build`
2. `cd widget && npm run build`
3. `wails build -s` (tra `go env GOPATH` trước, dùng `<GOPATH>/bin/wails.exe`)
4. `git checkout -- go.mod widget/package.json.md5 widget/wailsjs`
5. Mở app, vào Cài đặt, upload 1 GIF hover khác với GIF thường, bấm Áp dụng.
6. Rê chuột vào widget → phải thấy đổi sang GIF hover ngay; rê ra → đổi lại GIF thường ngay.
7. Bấm "Đặt lại" cho GIF hover, rê chuột vào widget lần nữa → phải **không đổi gì** (giữ GIF thường).
8. Rê chuột ra/vào liên tục nhiều lần nhanh → không bị giật/chồng hình, canvas luôn hiện đúng 1 GIF tại một thời điểm.

Expected: cả 5 bước trên đúng như mô tả.

- [ ] **Step 5: Commit**

```bash
git add settings-ui/src/views/WidgetView.vue settings-ui/src/i18n.js
git commit -m "feat(settings-ui): thêm upload/preview/reset GIF hover cho widget"
```
