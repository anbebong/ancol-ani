package main

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
)

// handleListWasmAdapters: GET /me/wasm-adapters?page=&pageSize=
func (s *server) handleListWasmAdapters(w http.ResponseWriter, r *http.Request, userID int64) {
	page, pageSize, offset := parsePagination(r)
	items, total, err := s.store.ListWasmAdapters(userID, pageSize, offset)
	if err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{
		"items": items, "total": total, "page": page, "pageSize": pageSize,
	})
}

// readWasmUpload reads a multipart "wasm" field, bounding the body size
// before anything is read into memory (same pattern as readGifUpload's
// maxGifBytes), then validates it with validateWasmUpload. Returns the raw
// bytes and the parsed info() map.
func readWasmUpload(r *http.Request) ([]byte, map[string]any, error) {
	r.Body = http.MaxBytesReader(nil, r.Body, maxWasmBytes)
	if err := r.ParseMultipartForm(maxWasmBytes); err != nil {
		return nil, nil, errWasmTooLarge
	}
	file, _, err := r.FormFile("wasm")
	if err != nil {
		return nil, nil, errWasmMissingFile
	}
	defer file.Close()

	raw := make([]byte, 0, 64<<10)
	buf := make([]byte, 32<<10)
	for {
		n, rerr := file.Read(buf)
		if n > 0 {
			raw = append(raw, buf[:n]...)
		}
		if rerr != nil {
			break
		}
	}

	info, err := validateWasmUpload(r.Context(), raw)
	if err != nil {
		return nil, nil, err
	}
	return raw, info, nil
}

// handleCreateWasmAdapter: POST /me/wasm-adapters (multipart field "wasm").
func (s *server) handleCreateWasmAdapter(w http.ResponseWriter, r *http.Request, userID int64) {
	data, info, err := readWasmUpload(r)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	// CreateWasmAdapter needs a path up front, but saveWasmFile names the
	// file after a numeric id - and the real row id only exists after the
	// insert, which itself needs a path. Store has no UpdatePath, so we
	// save the file under a random id (collision-safe: it's just a
	// filename, not a DB key) instead of the eventual row id.
	fileID, err := strconv.ParseInt(randomHex(8)[:15], 16, 64)
	if err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	path, err := saveWasmFile(userID, fileID, data)
	if err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}

	id, err := s.store.CreateWasmAdapter(userID, path, int64(len(data)), info)
	if err != nil {
		deleteWasmFile(path)
		if err == ErrQuota {
			http.Error(w, "da dat toi da so wasm adapter duoc phep, xoa 1 cai truoc khi them moi", http.StatusConflict)
			return
		}
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]int64{"id": id})
}

// dispatchMyWasmAdaptersSub handles /me/wasm-adapters/{id} and
// /me/wasm-adapters/{id}/{action}.
func (s *server) dispatchMyWasmAdaptersSub(w http.ResponseWriter, r *http.Request, userID int64) {
	rest := strings.TrimPrefix(r.URL.Path, "/me/wasm-adapters/")
	parts := strings.SplitN(rest, "/", 2)
	id, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil {
		http.Error(w, "invalid id", http.StatusBadRequest)
		return
	}
	action := ""
	if len(parts) == 2 {
		action = parts[1]
	}

	switch {
	case action == "" && r.Method == http.MethodDelete:
		s.handleDeleteWasmAdapter(w, r, userID, id)
	case action == "file" && r.Method == http.MethodGet:
		s.handleGetWasmAdapterFile(w, r, userID, id)
	case action == "share" && r.Method == http.MethodPost:
		s.handleShareWasmAdapter(w, r, userID, id)
	case action == "unshare" && r.Method == http.MethodPost:
		s.handleUnshareWasmAdapter(w, r, userID, id)
	default:
		http.NotFound(w, r)
	}
}

func (s *server) handleDeleteWasmAdapter(w http.ResponseWriter, r *http.Request, userID, id int64) {
	path, err := s.store.DeleteWasmAdapter(userID, id)
	if err == ErrNotFound {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	if err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	deleteWasmFile(path)
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) handleGetWasmAdapterFile(w http.ResponseWriter, r *http.Request, userID, id int64) {
	path, err := s.store.GetWasmAdapterPath(userID, id)
	if err == ErrNotFound {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	if err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	data, err := readWasmFile(path)
	if err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/wasm")
	w.Write(data)
}

func (s *server) handleShareWasmAdapter(w http.ResponseWriter, r *http.Request, userID, id int64) {
	var body struct {
		Tags string `json:"tags"`
	}
	json.NewDecoder(r.Body).Decode(&body)

	slug := randomHex(8)
	err := s.store.ShareWasmAdapter(userID, id, slug, normalizeTags(body.Tags))
	if err == ErrNotFound {
		http.Error(w, "khong tim thay wasm adapter", http.StatusNotFound)
		return
	}
	if err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"slug": slug})
}

func (s *server) handleUnshareWasmAdapter(w http.ResponseWriter, r *http.Request, userID, id int64) {
	if err := s.store.UnshareWasmAdapter(userID, id); err == ErrNotFound {
		http.Error(w, "not found", http.StatusNotFound)
		return
	} else if err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// handlePublicWasmList: GET /public/wasm?q=&page=&pageSize=
func (s *server) handlePublicWasmList(w http.ResponseWriter, r *http.Request, userID int64) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	sort := r.URL.Query().Get("sort") // "stars" = most starred first
	page, pageSize, offset := parsePagination(r)

	entries, total, err := s.store.ListPublicWasm(userID, pageSize, offset, q, sort)
	if err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{
		"items": entries, "total": total, "page": page, "pageSize": pageSize,
	})
}

// handlePublicWasmItem serves /public/wasm/{slug} (GET: raw .wasm bytes) and
// /public/wasm/{slug}/star (POST: star, DELETE: unstar - {stars, starred}).
func (s *server) handlePublicWasmItem(w http.ResponseWriter, r *http.Request, userID int64) {
	rest := strings.TrimPrefix(r.URL.Path, "/public/wasm/")
	if slug, ok := strings.CutSuffix(rest, "/star"); ok {
		var on bool
		switch r.Method {
		case http.MethodPost:
			on = true
		case http.MethodDelete:
			on = false
		default:
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		stars, starred, err := s.store.SetWasmStar(userID, slug, on)
		if err == ErrNotFound {
			http.Error(w, "khong tim thay wasm adapter cong khai", http.StatusNotFound)
			return
		}
		if err != nil {
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{"stars": stars, "starred": starred})
		return
	}

	slug := rest
	path, err := s.store.GetPublicWasmPath(slug)
	if err == ErrNotFound {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	if err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	data, err := readWasmFile(path)
	if err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/wasm")
	w.Write(data)
}

// handleAdminSetWasmQuota: PATCH /admin/users/{id}/wasm-quota {"quota": n}.
// Mirrors handleAdminSetQuota exactly, for the wasm adapter quota instead
// of the gif quota.
func (s *server) handleAdminSetWasmQuota(w http.ResponseWriter, r *http.Request, id int64) {
	var body struct {
		Quota int64 `json:"quota"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Quota < 0 || body.Quota > 50 {
		http.Error(w, "quota khong hop le (0-50)", http.StatusBadRequest)
		return
	}
	if err := s.store.SetWasmQuota(id, body.Quota); err == ErrNotFound {
		http.Error(w, "not found", http.StatusNotFound)
		return
	} else if err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// handleAdminUnpublishWasm: DELETE /admin/wasm/{slug}.
func (s *server) handleAdminUnpublishWasm(w http.ResponseWriter, r *http.Request, _ int64) {
	slug := strings.TrimPrefix(r.URL.Path, "/admin/wasm/")
	if err := s.store.AdminUnpublishWasm(slug); err == ErrNotFound {
		http.Error(w, "not found", http.StatusNotFound)
		return
	} else if err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
