package main

import (
	"fmt"
	"os"
	"path/filepath"
)

// wasmAdaptersDir resolves to data/wasm-adapters relative to the server's
// working directory - the same "data/" root as DB_DSN's default
// data/ancol-ani.db (see main.go's envOr call) - never hardcoded anywhere
// else.
func wasmAdaptersDir() string {
	return filepath.Join("data", "wasm-adapters")
}

// saveWasmFile writes data to wasmAdaptersDir()/<userID>/<id>.wasm,
// creating parent directories as needed, and returns the path to store in
// the DB row (store.go's wasm_adapters.path column).
func saveWasmFile(userID, id int64, data []byte) (string, error) {
	dir := filepath.Join(wasmAdaptersDir(), fmt.Sprintf("%d", userID))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	path := filepath.Join(dir, fmt.Sprintf("%d.wasm", id))
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return "", err
	}
	return path, nil
}

// readWasmFile reads back the bytes saved by saveWasmFile.
func readWasmFile(path string) ([]byte, error) {
	return os.ReadFile(path)
}

// deleteWasmFile removes the file at path. A file that is already gone is
// not an error - callers (e.g. deleting a DB row whose file was already
// cleaned up) should be able to retry/no-op freely.
func deleteWasmFile(path string) error {
	err := os.Remove(path)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}
