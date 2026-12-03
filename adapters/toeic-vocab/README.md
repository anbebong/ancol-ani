# Từ vựng TOEIC 600 (wasm adapter)

Adapter chữ cho widget Ancol-Ani: hiện 300 từ tiếng Anh thông dụng (mục tiêu
TOEIC 600) kèm nghĩa tiếng Việt, mỗi từ 1 dòng, xoay vòng trên widget. Thứ
tự 300 từ được xáo trộn lại mỗi lần app khởi động (dùng `env.random_seed`,
xem `docs/WASM-ADAPTER.md`). Không gọi mạng, không cần cấu hình gì.

## Build

```bash
cd adapters/toeic-vocab
cargo build --release --target wasm32-unknown-unknown
```

File ra: `target/wasm32-unknown-unknown/release/toeic_vocab.wasm`.

## Import vào app

Mở trang Settings của app (`localhost:<port>` → mục chữ widget/Text
adapter), import file `.wasm` trên, hoặc gọi trực tiếp:

```bash
curl -F wasm=@target/wasm32-unknown-unknown/release/toeic_vocab.wasm \
  http://localhost:48821/text-adapter
```

Sau đó chọn adapter này làm nguồn chữ đang hoạt động trong Settings.
