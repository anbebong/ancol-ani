// TOEIC vocab text adapter: no config, no network - hands the widget 300
// English-Vietnamese word pairs (docs/WASM-ADAPTER.md's ABI), shuffled to a
// different order every time the app starts using env.random_seed (the
// sandbox has no clock/syscall of its own to get real entropy from).
mod words;

static mut POLLED_ONCE: bool = false;
static mut LOGGED_ONCE: bool = false;

#[link(wasm_import_module = "env")]
extern "C" {
    fn random_seed() -> i64;
}

fn leak_packed(s: String) -> u64 {
    let bytes = s.into_bytes();
    let len = bytes.len() as u64;
    if len == 0 {
        return 0;
    }
    let boxed = bytes.into_boxed_slice();
    let ptr = Box::leak(boxed).as_ptr() as u64;
    (ptr << 32) | len
}

#[no_mangle]
pub extern "C" fn alloc(size: u32) -> u32 {
    let buf = vec![0u8; size as usize].into_boxed_slice();
    Box::leak(buf).as_ptr() as u32
}

#[no_mangle]
pub extern "C" fn config_schema() -> u64 {
    leak_packed("[]".to_string())
}

#[no_mangle]
pub extern "C" fn configure(_ptr: u32, _len: u32) {}

// xorshift64*: good enough to shuffle 300 items, no crypto quality needed -
// just something that varies per run, seeded from the host's real entropy.
struct Xorshift64(u64);

impl Xorshift64 {
    fn next(&mut self) -> u64 {
        let mut x = self.0;
        x ^= x << 13;
        x ^= x >> 7;
        x ^= x << 17;
        self.0 = x;
        x
    }
}

fn shuffled_lines() -> String {
    let seed = unsafe { random_seed() } as u64;
    // xorshift64 requires a non-zero state.
    let mut rng = Xorshift64(if seed == 0 { 0x9E3779B97F4A7C15 } else { seed });

    let mut indices: Vec<usize> = (0..words::WORDS.len()).collect();
    for i in (1..indices.len()).rev() {
        let j = (rng.next() as usize) % (i + 1);
        indices.swap(i, j);
    }

    indices
        .into_iter()
        .map(|i| {
            let (word, meaning) = words::WORDS[i];
            format!("{} - {}", word, meaning)
        })
        .collect::<Vec<_>>()
        .join("\n")
}

#[no_mangle]
pub extern "C" fn poll() -> u64 {
    if unsafe { POLLED_ONCE } {
        return 0;
    }
    unsafe {
        POLLED_ONCE = true;
    }
    leak_packed(shuffled_lines())
}

#[no_mangle]
pub extern "C" fn info() -> u64 {
    leak_packed(
        r#"{"name":"Từ vựng TOEIC 600","description":"300 từ vựng tiếng Anh thông dụng kèm nghĩa tiếng Việt, mục tiêu TOEIC 600, thứ tự xáo trộn mỗi lần mở app","author":"Claude","version":"1.0.0"}"#
            .to_string(),
    )
}

#[no_mangle]
pub extern "C" fn status() -> u64 {
    leak_packed(r#"{"state":"ok"}"#.to_string())
}

#[no_mangle]
pub extern "C" fn log() -> u64 {
    if unsafe { LOGGED_ONCE } {
        return 0;
    }
    unsafe {
        LOGGED_ONCE = true;
    }
    leak_packed("Đã nạp 300 từ vựng TOEIC".to_string())
}
