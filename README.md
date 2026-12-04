# Ancol-Ani

<p align="center"><img src="docs/anh-chup-man-hinh.gif" alt="Widget GIF ở góc màn hình và trang settings Ancol-Ani"></p>

App client tạo một hoạt ảnh nhỏ sinh động trên góc màn hình (Go + Wails), hỗ trợ linh hoạt kết nối.

Widget là một GIF nổi ở góc màn hình bạn chọn (ảnh trên, góc trái dưới), luôn trên cùng, không chặn click, có thể kèm chữ hiển thị bên cạnh. Toàn bộ GIF/chữ hiển thị, màu sắc, vị trí đều chỉnh được qua trang settings (ảnh trên) mở bằng cách phải chuột vào widget.

## Tính năng chính

- Widget hoạt ảnh (GIF) + chữ, luôn nổi trên cùng, không chặn click, tự định vị lại khi đổi màn hình/độ phân giải.
- Chọn vị trí hiển thị (4 góc màn hình), đổi chữ, đổi GIF chính và GIF hiện riêng khi rê chuột vào widget — tất cả qua trang settings local mở bằng cách phải chuột vào widget.
- Tự chọn màu giao diện cho trang settings (4 bộ màu, áp dụng cả trang web của sync server).
- Bật/tắt khởi động cùng Windows.
- Liên kết tài khoản (tùy chọn) để đồng bộ/chia sẻ GIF giữa các thiết bị qua sync server riêng, có trang quản trị user cho admin.
- Nguồn chữ hiển thị tự động qua module `.wasm` tự viết (gọi API, v.v.), bên cạnh nhập tay.
- Chỉ chạy một widget cùng lúc; cửa sổ settings mở trong WebView2 riêng, không phải trình duyệt.
- Không đăng nhập thì mọi thứ chỉ nằm trên máy mình, không ai bên ngoài truy cập được.

Chi tiết kiến trúc, build, API, luồng liên kết tài khoản: xem [CLAUDE.md](CLAUDE.md) và [docs/DEV-NOTES.md](docs/DEV-NOTES.md).

## Cấu trúc thư mục

| Thư mục | Là gì |
|---|---|
| repo root (`app.go`, `main.go`) | App desktop Wails: widget + server local |
| `widget/` | UI widget (GIF + chữ) |
| `settings-ui/` | Trang settings local — Vue 3 |
| `cmd/server/` | Sync server Go (đồng bộ/chia sẻ GIF qua tài khoản) |
| `cmd/server/portal/` | Web portal của sync server — Vue 3 |
| `theme/` | Thiết kế dùng chung giữa `settings-ui/` và `portal/` |

## Phát triển

Máy dev đặt `NODE_ENV=production` thì cần cài bằng `npm ci --include=dev` (hoặc `npm install --include=dev`) cho cả `settings-ui/`, `widget/` và `cmd/server/portal/`.

```sh
# App desktop
cd settings-ui && npm run build
cd ../widget && npm run build
wails build -s   # -s vì Wails tự cài npm sẽ thiếu vite

# Sync server
cd cmd/server/portal && npm run build
go run ./cmd/server
```

Build xong, khôi phục file Wails tự sửa: `git checkout -- go.mod widget/package.json.md5 widget/wailsjs`.

## Build

Build bản production: `wails build`. Exe nằm ở `build/bin/ancol-ani.exe`, nhúng sẵn toàn bộ UI (`go:embed`) — chỉ cần gửi đúng 1 file exe, máy nhận cần có Microsoft Edge WebView2 Runtime (có sẵn trên hầu hết Windows 10/11).

## Phiên bản & changelog

Xem [CHANGELOG.md](CHANGELOG.md).
