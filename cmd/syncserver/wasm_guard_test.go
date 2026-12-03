package main

import (
	"bytes"
	"context"
	"os"
	"strings"
	"testing"
	"time"
)

// --- minimal hand-rolled WASM module builder for negative-path fixtures ---
//
// There is no WAT-to-wasm tool available on this machine, so the
// missing-export / bad-info fixtures below are assembled byte-by-byte. Each
// function is a trivial stub; only info() returns a real string (read from
// a data segment). This is enough to exercise wazero instantiation + the
// export/info checks in wasm_guard.go without needing a real toolchain.

func uleb128(v uint32) []byte {
	var out []byte
	for {
		b := byte(v & 0x7f)
		v >>= 7
		if v != 0 {
			out = append(out, b|0x80)
		} else {
			out = append(out, b)
			break
		}
	}
	return out
}

func sleb128(v int64) []byte {
	var out []byte
	more := true
	for more {
		b := byte(v & 0x7f)
		v >>= 7
		if (v == 0 && b&0x40 == 0) || (v == -1 && b&0x40 != 0) {
			more = false
		} else {
			b |= 0x80
		}
		out = append(out, b)
	}
	return out
}

func section(id byte, content []byte) []byte {
	out := []byte{id}
	out = append(out, uleb128(uint32(len(content)))...)
	out = append(out, content...)
	return out
}

// buildWasmFixture builds a module exporting exactly the functions named in
// exports (a subset/ordering of the 7 required ABI exports), whose info()
// (if included) returns infoJSON.
func buildWasmFixture(t *testing.T, exports []string, infoJSON string) []byte {
	t.Helper()

	type fnSpec struct {
		name    string
		typeIdx uint32
	}
	// type0: (i32) -> i32   (alloc)
	// type1: () -> i64      (config_schema/poll/info/status/log)
	// type2: (i32,i32) -> () (configure)
	allSpecs := map[string]fnSpec{
		"alloc":         {"alloc", 0},
		"config_schema": {"config_schema", 1},
		"configure":     {"configure", 2},
		"poll":          {"poll", 1},
		"info":          {"info", 1},
		"status":        {"status", 1},
		"log":           {"log", 1},
	}

	var specs []fnSpec
	for _, name := range exports {
		specs = append(specs, allSpecs[name])
	}

	// --- type section ---
	var typeSec []byte
	typeSec = append(typeSec, uleb128(3)...)
	typeSec = append(typeSec, 0x60, 0x01, 0x7f, 0x01, 0x7f) // type0
	typeSec = append(typeSec, 0x60, 0x00, 0x01, 0x7e)       // type1
	typeSec = append(typeSec, 0x60, 0x02, 0x7f, 0x7f, 0x00) // type2

	// --- function section ---
	var funcSec []byte
	funcSec = append(funcSec, uleb128(uint32(len(specs)))...)
	for _, s := range specs {
		funcSec = append(funcSec, uleb128(s.typeIdx)...)
	}

	// --- memory section: 1 memory, min 1 page ---
	memSec := append(uleb128(1), 0x00)
	memSec = append(memSec, uleb128(1)...)

	// --- data for info() string, placed at offset 256 ---
	const dataOffset = 256
	infoBytes := []byte(infoJSON)
	packedInfo := (uint64(dataOffset) << 32) | uint64(len(infoBytes))

	// --- code section ---
	var codeSec []byte
	codeSec = append(codeSec, uleb128(uint32(len(specs)))...)
	for _, s := range specs {
		var body []byte
		body = append(body, uleb128(0)...) // no locals
		switch s.name {
		case "alloc":
			body = append(body, 0x41, 0x00) // i32.const 0
		case "configure":
			// no instructions, no result
		case "info":
			body = append(body, 0x42) // i64.const
			body = append(body, sleb128(int64(packedInfo))...)
		default: // config_schema/poll/status/log -> i64.const 0 (empty)
			body = append(body, 0x42, 0x00)
		}
		body = append(body, 0x0b) // end
		codeSec = append(codeSec, uleb128(uint32(len(body)))...)
		codeSec = append(codeSec, body...)
	}

	// --- export section: one per function (same order/index) + memory ---
	var expSec []byte
	expSec = append(expSec, uleb128(uint32(len(specs)+1))...)
	for i, s := range specs {
		expSec = append(expSec, uleb128(uint32(len(s.name)))...)
		expSec = append(expSec, []byte(s.name)...)
		expSec = append(expSec, 0x00) // func kind
		expSec = append(expSec, uleb128(uint32(i))...)
	}
	expSec = append(expSec, uleb128(uint32(len("memory")))...)
	expSec = append(expSec, []byte("memory")...)
	expSec = append(expSec, 0x02) // mem kind
	expSec = append(expSec, uleb128(0)...)

	// --- data section ---
	var dataSec []byte
	dataSec = append(dataSec, uleb128(1)...) // 1 segment
	dataSec = append(dataSec, uleb128(0)...) // flags: active, memidx 0
	dataSec = append(dataSec, 0x41)          // i32.const
	dataSec = append(dataSec, sleb128(dataOffset)...)
	dataSec = append(dataSec, 0x0b) // end
	dataSec = append(dataSec, uleb128(uint32(len(infoBytes)))...)
	dataSec = append(dataSec, infoBytes...)

	var out []byte
	out = append(out, []byte("\x00asm")...)
	out = append(out, 0x01, 0x00, 0x00, 0x00)
	out = append(out, section(1, typeSec)...)
	out = append(out, section(3, funcSec)...)
	out = append(out, section(5, memSec)...)
	out = append(out, section(7, expSec)...)
	out = append(out, section(10, codeSec)...)
	out = append(out, section(11, dataSec)...)
	return out
}

// buildLoopingInfoWasmFixture is a variant of buildWasmFixture whose info()
// body is an infinite loop (loop / br 0 / end) instead of returning a
// packed string - used to prove the validator's timeout actually cuts off
// guest execution rather than merely wrapping a call that returns quickly.
func buildLoopingInfoWasmFixture(t *testing.T, exports []string) []byte {
	t.Helper()

	type fnSpec struct {
		name    string
		typeIdx uint32
	}
	allSpecs := map[string]fnSpec{
		"alloc":         {"alloc", 0},
		"config_schema": {"config_schema", 1},
		"configure":     {"configure", 2},
		"poll":          {"poll", 1},
		"info":          {"info", 1},
		"status":        {"status", 1},
		"log":           {"log", 1},
	}

	var specs []fnSpec
	for _, name := range exports {
		specs = append(specs, allSpecs[name])
	}

	var typeSec []byte
	typeSec = append(typeSec, uleb128(3)...)
	typeSec = append(typeSec, 0x60, 0x01, 0x7f, 0x01, 0x7f) // type0
	typeSec = append(typeSec, 0x60, 0x00, 0x01, 0x7e)       // type1
	typeSec = append(typeSec, 0x60, 0x02, 0x7f, 0x7f, 0x00) // type2

	var funcSec []byte
	funcSec = append(funcSec, uleb128(uint32(len(specs)))...)
	for _, s := range specs {
		funcSec = append(funcSec, uleb128(s.typeIdx)...)
	}

	memSec := append(uleb128(1), 0x00)
	memSec = append(memSec, uleb128(1)...)

	var codeSec []byte
	codeSec = append(codeSec, uleb128(uint32(len(specs)))...)
	for _, s := range specs {
		var body []byte
		body = append(body, uleb128(0)...) // no locals
		switch s.name {
		case "alloc":
			body = append(body, 0x41, 0x00) // i32.const 0
		case "configure":
			// no instructions, no result
		case "info":
			// loop / br 0 / end (loop) -> never terminates; the loop body
			// unconditionally branches back to itself, so falling off the
			// loop's own "end" is impossible at runtime, but the outer
			// function frame isn't automatically marked unreachable by
			// that alone (only the loop's own frame is) - add an explicit
			// "unreachable" opcode so validation doesn't require a real
			// i64 result on a path that can never actually execute.
			body = append(body, 0x03, 0x40) // loop, blocktype empty
			body = append(body, 0x0c, 0x00) // br 0
			body = append(body, 0x0b)       // end (loop)
			body = append(body, 0x00)       // unreachable
		default:
			body = append(body, 0x42, 0x00)
		}
		body = append(body, 0x0b) // end (function)
		codeSec = append(codeSec, uleb128(uint32(len(body)))...)
		codeSec = append(codeSec, body...)
	}

	var expSec []byte
	expSec = append(expSec, uleb128(uint32(len(specs)+1))...)
	for i, s := range specs {
		expSec = append(expSec, uleb128(uint32(len(s.name)))...)
		expSec = append(expSec, []byte(s.name)...)
		expSec = append(expSec, 0x00) // func kind
		expSec = append(expSec, uleb128(uint32(i))...)
	}
	expSec = append(expSec, uleb128(uint32(len("memory")))...)
	expSec = append(expSec, []byte("memory")...)
	expSec = append(expSec, 0x02) // mem kind
	expSec = append(expSec, uleb128(0)...)

	var out []byte
	out = append(out, []byte("\x00asm")...)
	out = append(out, 0x01, 0x00, 0x00, 0x00)
	out = append(out, section(1, typeSec)...)
	out = append(out, section(3, funcSec)...)
	out = append(out, section(5, memSec)...)
	out = append(out, section(7, expSec)...)
	out = append(out, section(10, codeSec)...)
	return out
}

func TestValidateWasmUpload_LoopingModuleIsCutOff(t *testing.T) {
	data := buildLoopingInfoWasmFixture(t, fullExports)

	done := make(chan struct{})
	var err error
	go func() {
		_, err = validateWasmUpload(context.Background(), data)
		close(done)
	}()

	select {
	case <-done:
		if err == nil {
			t.Fatal("expected an error for a module whose info() never returns")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("validateWasmUpload did not return within 5s for a looping module - timeout is not cutting off guest execution")
	}
}

var fullExports = []string{"alloc", "config_schema", "configure", "poll", "info", "status", "log"}

const validInfoJSON = `{"name":"Test","description":"demo adapter","author":"me","version":"1.0"}`

func TestValidateWasmUpload_Valid(t *testing.T) {
	// testdata/test-adapter.wasm predates the status/log exports added to
	// the ABI later (docs/WASM-ADAPTER.md), so it fails the full 7-export
	// check on its own; build a fixture satisfying the current ABI here
	// instead of reinventing a toolchain to update that binary fixture.
	data := buildWasmFixture(t, fullExports, validInfoJSON)
	info, err := validateWasmUpload(context.Background(), data)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	for _, key := range []string{"name", "description", "author", "version"} {
		if _, ok := info[key]; !ok {
			t.Errorf("expected info to have key %q, got %v", key, info)
		}
	}
}

func TestValidateWasmUpload_MissingExport(t *testing.T) {
	exports := []string{"alloc", "config_schema", "configure", "poll", "info", "status"} // no "log"
	data := buildWasmFixture(t, exports, validInfoJSON)
	_, err := validateWasmUpload(context.Background(), data)
	if err == nil {
		t.Fatal("expected error for missing export, got nil")
	}
	if !strings.Contains(err.Error(), "log") {
		t.Errorf("expected error to mention \"log\", got %q", err.Error())
	}
}

func TestValidateWasmUpload_InfoMissingRequiredField(t *testing.T) {
	infoJSON := `{"name":"Test","description":"demo adapter","version":"1.0"}` // no "author"
	data := buildWasmFixture(t, fullExports, infoJSON)
	_, err := validateWasmUpload(context.Background(), data)
	if err == nil {
		t.Fatal("expected error for missing required info field, got nil")
	}
	if !strings.Contains(err.Error(), "author") {
		t.Errorf("expected error to mention \"author\", got %q", err.Error())
	}
}

func TestValidateWasmUpload_InfoFieldTooLong(t *testing.T) {
	longDesc := strings.Repeat("x", 300)
	infoJSON := `{"name":"Test","description":"` + longDesc + `","author":"me","version":"1.0"}`
	data := buildWasmFixture(t, fullExports, infoJSON)
	_, err := validateWasmUpload(context.Background(), data)
	if err == nil {
		t.Fatal("expected error for too-long info field, got nil")
	}
	if !strings.Contains(err.Error(), "description") {
		t.Errorf("expected error to mention \"description\", got %q", err.Error())
	}
}

func TestValidateWasmUpload_NotWasm(t *testing.T) {
	data := []byte("this is definitely not a wasm module, just random text padding to be non-trivial length")
	_, err := validateWasmUpload(context.Background(), data)
	if err == nil {
		t.Fatal("expected error for non-wasm bytes, got nil")
	}
}

func TestSaveAndDeleteWasmFile_RoundTrip(t *testing.T) {
	origDir := wasmAdaptersDirOverrideForTest(t)
	_ = origDir

	want := []byte("fake wasm bytes for round trip test")
	path, err := saveWasmFile(42, 7, want)
	if err != nil {
		t.Fatalf("saveWasmFile: %v", err)
	}
	got, err := readWasmFile(path)
	if err != nil {
		t.Fatalf("readWasmFile: %v", err)
	}
	if !bytes.Equal(got, want) {
		t.Errorf("round trip mismatch: got %q want %q", got, want)
	}

	if err := deleteWasmFile(path); err != nil {
		t.Fatalf("deleteWasmFile: %v", err)
	}
	if err := deleteWasmFile(path); err != nil {
		t.Errorf("deleteWasmFile on already-gone file should be a no-op, got %v", err)
	}
}

// wasmAdaptersDirOverrideForTest chdirs into a temp directory for the
// duration of the test so saveWasmFile's data/wasm-adapters path doesn't
// touch the real repo's data/ directory, restoring the original working
// directory on cleanup.
func wasmAdaptersDirOverrideForTest(t *testing.T) string {
	t.Helper()
	orig, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	dir := t.TempDir()
	if err := os.Chdir(dir); err != nil {
		t.Fatalf("chdir: %v", err)
	}
	t.Cleanup(func() {
		_ = os.Chdir(orig)
	})
	return orig
}
