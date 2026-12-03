package main

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/api"
)

// Upload validation for text-adapter .wasm files - mirrors the client-side
// contract in wasmsource.go (loadWasmAdapter + validateAdapterInfo) but
// lives in this separate `main` package (cmd/syncserver can't import the
// root package), so the ABI checks are intentionally duplicated here.
//
// This validator NEVER calls configure()/poll() on the module - only
// info() - and registers stub host imports that never touch the network
// or a real RNG, since the bytes being validated come from an untrusted
// upload on the public internet.
const maxWasmBytes int64 = 5 << 20

var (
	errWasmTooLarge      = httpErr{"wasm qua nang (toi da 5MB)"}
	errWasmMissingFile   = httpErr{"missing wasm file"}
	errWasmInvalidModule = httpErr{"wasm module khong hop le"}
	errWasmMissingExport = httpErr{"wasm module thieu export bat buoc"}
	errWasmInvalidInfo   = httpErr{"wasm module thieu thong tin bat buoc hoac khong hop le"}
)

// wasmAdapterRequiredExports are the exports every uploaded adapter must
// have, matching wasmsource.go's wasmAdapter struct fields exactly.
var wasmAdapterRequiredExports = []string{
	"alloc", "config_schema", "configure", "poll", "info", "status", "log",
}

// adapterInfoRequiredKeys/adapterInfoMaxFieldLen duplicate wasmsource.go's
// constants of the same name - see package doc comment above for why.
const adapterInfoMaxFieldLen = 255

var adapterInfoRequiredKeys = []string{"name", "description", "author", "version"}

// stubHostHTTPFetch always reports "no data" (packed(0,0)) - it NEVER
// performs a real network call. Safe to run against untrusted bytes
// because the validator never calls poll()/configure(), the only exports
// that could invoke env.http_fetch, but the import is still registered so
// instantiation of modules that declare it doesn't fail.
func stubHostHTTPFetch(ctx context.Context, mod api.Module, stack []uint64) {
	stack[0] = 0
}

// stubHostRandomSeed returns a fixed constant - never a real random value -
// for the same reason as stubHostHTTPFetch: this call path never observes
// it (configure/poll are never invoked), so determinism here is harmless.
func stubHostRandomSeed(ctx context.Context, mod api.Module, stack []uint64) {
	stack[0] = 1
}

func wasmPacked(v uint64) (ptr, length uint32) {
	return uint32(v >> 32), uint32(v)
}

func wasmReadString(mod api.Module, v uint64) (string, error) {
	ptr, length := wasmPacked(v)
	if length == 0 {
		return "", nil
	}
	buf, ok := mod.Memory().Read(ptr, length)
	if !ok {
		return "", fmt.Errorf("module loi khi doc du lieu")
	}
	out := make([]byte, length)
	copy(out, buf)
	return string(out), nil
}

// validateWasmUpload instantiates wasmBytes in a sandboxed wazero runtime,
// checks every required export is present, then calls ONLY info() (never
// configure/poll) and validates the returned JSON. Returns the parsed info
// map on success.
func validateWasmUpload(ctx context.Context, wasmBytes []byte) (map[string]any, error) {
	if len(wasmBytes) == 0 {
		return nil, errWasmMissingFile
	}
	if int64(len(wasmBytes)) > maxWasmBytes {
		return nil, errWasmTooLarge
	}

	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()

	rt := wazero.NewRuntimeWithConfig(ctx, wazero.NewRuntimeConfig().
		WithCloseOnContextDone(true).
		WithMemoryLimitPages(256))
	defer rt.Close(ctx)

	_, err := rt.NewHostModuleBuilder("env").
		NewFunctionBuilder().
		WithGoModuleFunction(api.GoModuleFunc(stubHostHTTPFetch), []api.ValueType{api.ValueTypeI32, api.ValueTypeI32}, []api.ValueType{api.ValueTypeI64}).
		Export("http_fetch").
		NewFunctionBuilder().
		WithGoModuleFunction(api.GoModuleFunc(stubHostRandomSeed), []api.ValueType{}, []api.ValueType{api.ValueTypeI64}).
		Export("random_seed").
		Instantiate(ctx)
	if err != nil {
		return nil, errWasmInvalidModule
	}

	mod, err := rt.Instantiate(ctx, wasmBytes)
	if err != nil {
		return nil, errWasmInvalidModule
	}
	defer mod.Close(ctx)

	var missing []string
	for _, name := range wasmAdapterRequiredExports {
		if mod.ExportedFunction(name) == nil {
			missing = append(missing, name)
		}
	}
	if len(missing) > 0 {
		return nil, httpErr{fmt.Sprintf("wasm module thieu export bat buoc: %v", missing)}
	}

	infoFn := mod.ExportedFunction("info")
	res, err := infoFn.Call(ctx)
	if err != nil {
		return nil, httpErr{fmt.Sprintf("goi info() loi: %v", err)}
	}
	raw, err := wasmReadString(mod, res[0])
	if err != nil {
		return nil, httpErr{fmt.Sprintf("info() tra ve du lieu loi: %v", err)}
	}

	return validateWasmAdapterInfo(raw)
}

// validateWasmAdapterInfo duplicates wasmsource.go's validateAdapterInfo -
// see the package doc comment for why this is deliberate.
func validateWasmAdapterInfo(raw string) (map[string]any, error) {
	var info map[string]any
	if err := json.Unmarshal([]byte(raw), &info); err != nil {
		return nil, httpErr{fmt.Sprintf("thong tin module khong hop le: %v", err)}
	}
	for _, key := range adapterInfoRequiredKeys {
		v, ok := info[key].(string)
		if !ok || strings.TrimSpace(v) == "" {
			return nil, httpErr{fmt.Sprintf("module thieu thong tin bat buoc %q", key)}
		}
	}
	for key, v := range info {
		s, ok := v.(string)
		if !ok {
			continue
		}
		if len([]rune(s)) > adapterInfoMaxFieldLen {
			return nil, httpErr{fmt.Sprintf("thong tin module o truong %q dai qua %d ky tu", key, adapterInfoMaxFieldLen)}
		}
	}
	return info, nil
}
