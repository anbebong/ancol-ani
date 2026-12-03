package main

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"testing"
)

// newWasmTestServer builds a real server + mux with exactly the routes this
// file's tests exercise, wired the same way main.go wires them, and serves
// it via httptest.NewServer so requests go through the real mux/middleware
// chain (not direct handler calls) - this is what proves /public/wasm
// reaches the wasm handler and not the pre-existing GIF one on /public/.
func newWasmTestServer(t *testing.T) (*httptest.Server, *server) {
	t.Helper()
	// wasm files land under data/wasm-adapters relative to cwd - isolate
	// each test in its own temp cwd, same approach as wasm_guard_test.go.
	wasmAdaptersDirOverrideForTest(t)

	st := newTestStore(t)
	s := &server{store: st, jwtSecret: []byte("test-secret"), limits: newLimiter(), allowRegister: true}

	mux := http.NewServeMux()
	mux.HandleFunc("/me/wasm-adapters", s.withCORS(s.dispatchMyWasmAdaptersRoot))
	mux.HandleFunc("/me/wasm-adapters/", s.withCORS(s.requireAuth(s.dispatchMyWasmAdaptersSub)))
	mux.HandleFunc("/public", s.withCORS(s.requireAuth(s.handlePublicList)))
	mux.HandleFunc("/public/", s.withCORS(s.requireAuth(s.handlePublicItem)))
	mux.HandleFunc("/public/wasm", s.withCORS(s.requireAuth(s.handlePublicWasmList)))
	mux.HandleFunc("/public/wasm/", s.withCORS(s.requireAuth(s.handlePublicWasmItem)))
	mux.HandleFunc("/admin/users/", s.withCORS(s.requireAdmin(s.dispatchAdminUsersSub)))
	mux.HandleFunc("/admin/wasm/", s.withCORS(s.requireAdmin(s.handleAdminUnpublishWasm)))

	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv, s
}

// wasmTestUser creates a user and returns a bearer token for it.
func wasmTestUser(t *testing.T, s *server, username string) (userID int64, token string) {
	t.Helper()
	id, err := s.store.CreateUser(username, "x")
	if err != nil {
		t.Fatal(err)
	}
	tok, err := s.issueToken(id)
	if err != nil {
		t.Fatal(err)
	}
	return id, tok
}

func multipartWasmRequest(t *testing.T, data []byte) (*bytes.Buffer, string) {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, err := mw.CreateFormFile("wasm", "adapter.wasm")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := fw.Write(data); err != nil {
		t.Fatal(err)
	}
	if err := mw.Close(); err != nil {
		t.Fatal(err)
	}
	return &buf, mw.FormDataContentType()
}

func doWasmReq(t *testing.T, method, url, token string, body *bytes.Buffer, contentType string) *http.Response {
	t.Helper()
	var reqBody *bytes.Reader
	if body != nil {
		reqBody = bytes.NewReader(body.Bytes())
	} else {
		reqBody = bytes.NewReader(nil)
	}
	req, err := http.NewRequest(method, url, reqBody)
	if err != nil {
		t.Fatal(err)
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	return resp
}

func validWasmFixture(t *testing.T) []byte {
	t.Helper()
	return buildWasmFixture(t, fullExports, validInfoJSON)
}

func TestHandleCreateWasmAdapter_RejectsInvalidModule(t *testing.T) {
	srv, s := newWasmTestServer(t)
	_, token := wasmTestUser(t, s, "alice")

	body, ct := multipartWasmRequest(t, []byte("not a real wasm module"))
	resp := doWasmReq(t, http.MethodPost, srv.URL+"/me/wasm-adapters", token, body, ct)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("status: %d, want 400", resp.StatusCode)
	}
}

func TestHandleCreateWasmAdapter_RejectsOverQuota(t *testing.T) {
	srv, s := newWasmTestServer(t)
	_, token := wasmTestUser(t, s, "alice")
	data := validWasmFixture(t)

	var lastStatus int
	for i := int64(0); i < defaultWasmQuota+1; i++ {
		body, ct := multipartWasmRequest(t, data)
		resp := doWasmReq(t, http.MethodPost, srv.URL+"/me/wasm-adapters", token, body, ct)
		lastStatus = resp.StatusCode
		resp.Body.Close()
	}
	if lastStatus != http.StatusConflict {
		t.Fatalf("last upload status: %d, want 409", lastStatus)
	}
}

func TestHandleListWasmAdapters_Paginated(t *testing.T) {
	srv, s := newWasmTestServer(t)
	_, token := wasmTestUser(t, s, "alice")
	data := validWasmFixture(t)

	for i := 0; i < 3; i++ {
		body, ct := multipartWasmRequest(t, data)
		resp := doWasmReq(t, http.MethodPost, srv.URL+"/me/wasm-adapters", token, body, ct)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("create #%d: status %d", i, resp.StatusCode)
		}
		resp.Body.Close()
	}

	resp := doWasmReq(t, http.MethodGet, srv.URL+"/me/wasm-adapters?pageSize=2", token, nil, "")
	defer resp.Body.Close()
	var out struct {
		Items []WasmAdapterMeta `json:"items"`
		Total int64             `json:"total"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		t.Fatal(err)
	}
	if out.Total != 3 || len(out.Items) != 2 {
		t.Fatalf("got total=%d items=%d, want total=3 items=2", out.Total, len(out.Items))
	}
}

func TestHandleGetWasmAdapterFile_NotOwner(t *testing.T) {
	srv, s := newWasmTestServer(t)
	_, tokenA := wasmTestUser(t, s, "alice")
	_, tokenB := wasmTestUser(t, s, "bob")
	data := validWasmFixture(t)

	body, ct := multipartWasmRequest(t, data)
	createResp := doWasmReq(t, http.MethodPost, srv.URL+"/me/wasm-adapters", tokenA, body, ct)
	var created struct {
		ID int64 `json:"id"`
	}
	json.NewDecoder(createResp.Body).Decode(&created)
	createResp.Body.Close()

	resp := doWasmReq(t, http.MethodGet, srv.URL+"/me/wasm-adapters/"+itoa(created.ID)+"/file", tokenB, nil, "")
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("status: %d, want 404", resp.StatusCode)
	}
}

func TestHandleDeleteWasmAdapter_RemovesFileFromDisk(t *testing.T) {
	srv, s := newWasmTestServer(t)
	alice, token := wasmTestUser(t, s, "alice")
	data := validWasmFixture(t)

	body, ct := multipartWasmRequest(t, data)
	createResp := doWasmReq(t, http.MethodPost, srv.URL+"/me/wasm-adapters", token, body, ct)
	var created struct {
		ID int64 `json:"id"`
	}
	json.NewDecoder(createResp.Body).Decode(&created)
	createResp.Body.Close()

	path, err := s.store.GetWasmAdapterPath(alice, created.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("file should exist before delete: %v", err)
	}

	resp := doWasmReq(t, http.MethodDelete, srv.URL+"/me/wasm-adapters/"+itoa(created.ID), token, nil, "")
	resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("status: %d, want 204", resp.StatusCode)
	}

	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("file should be gone after delete, stat err: %v", err)
	}
}

func TestHandleShareThenPublicList_ShowsItem(t *testing.T) {
	srv, s := newWasmTestServer(t)
	_, token := wasmTestUser(t, s, "alice")
	data := validWasmFixture(t)

	body, ct := multipartWasmRequest(t, data)
	createResp := doWasmReq(t, http.MethodPost, srv.URL+"/me/wasm-adapters", token, body, ct)
	var created struct {
		ID int64 `json:"id"`
	}
	json.NewDecoder(createResp.Body).Decode(&created)
	createResp.Body.Close()

	shareResp := doWasmReq(t, http.MethodPost, srv.URL+"/me/wasm-adapters/"+itoa(created.ID)+"/share", token, nil, "")
	var shared struct {
		Slug string `json:"slug"`
	}
	json.NewDecoder(shareResp.Body).Decode(&shared)
	shareResp.Body.Close()
	if shared.Slug == "" {
		t.Fatal("expected a non-empty slug")
	}

	// Test /public/wasm hits the wasm handler, not the GIF /public/ one, by
	// checking the shape of the response (items carry wasm-only fields) and
	// that the shared item's snapshot name shows up.
	listResp := doWasmReq(t, http.MethodGet, srv.URL+"/public/wasm", token, nil, "")
	defer listResp.Body.Close()
	var out struct {
		Items []PublicWasmEntry `json:"items"`
		Total int64             `json:"total"`
	}
	if err := json.NewDecoder(listResp.Body).Decode(&out); err != nil {
		t.Fatal(err)
	}
	found := findWasmEntry(out.Items, shared.Slug)
	if found == nil {
		t.Fatalf("shared adapter not found in /public/wasm list: %+v", out.Items)
	}
	if found.Name != "Test" {
		t.Fatalf("name: got %q, want %q (from validInfoJSON)", found.Name, "Test")
	}
}

func TestHandlePublicWasmStar_TogglesAndReturnsCount(t *testing.T) {
	srv, s := newWasmTestServer(t)
	_, tokenA := wasmTestUser(t, s, "alice")
	_, tokenB := wasmTestUser(t, s, "bob")
	data := validWasmFixture(t)

	body, ct := multipartWasmRequest(t, data)
	createResp := doWasmReq(t, http.MethodPost, srv.URL+"/me/wasm-adapters", tokenA, body, ct)
	var created struct {
		ID int64 `json:"id"`
	}
	json.NewDecoder(createResp.Body).Decode(&created)
	createResp.Body.Close()

	shareResp := doWasmReq(t, http.MethodPost, srv.URL+"/me/wasm-adapters/"+itoa(created.ID)+"/share", tokenA, nil, "")
	var shared struct {
		Slug string `json:"slug"`
	}
	json.NewDecoder(shareResp.Body).Decode(&shared)
	shareResp.Body.Close()

	starResp := doWasmReq(t, http.MethodPost, srv.URL+"/public/wasm/"+shared.Slug+"/star", tokenB, nil, "")
	var starOut struct {
		Stars   int64 `json:"stars"`
		Starred bool  `json:"starred"`
	}
	json.NewDecoder(starResp.Body).Decode(&starOut)
	starResp.Body.Close()
	if starOut.Stars != 1 || !starOut.Starred {
		t.Fatalf("after star: %+v", starOut)
	}

	unstarResp := doWasmReq(t, http.MethodDelete, srv.URL+"/public/wasm/"+shared.Slug+"/star", tokenB, nil, "")
	json.NewDecoder(unstarResp.Body).Decode(&starOut)
	unstarResp.Body.Close()
	if starOut.Stars != 0 || starOut.Starred {
		t.Fatalf("after unstar: %+v", starOut)
	}
}

func TestHandleAdminSetWasmQuota_OutOfRange(t *testing.T) {
	srv, s := newWasmTestServer(t)
	_, adminToken := wasmTestUser(t, s, "admin")
	target, _ := wasmTestUser(t, s, "alice")
	if err := s.store.SetAdmin("admin", true); err != nil {
		t.Fatal(err)
	}

	body := bytes.NewBufferString(`{"quota": 51}`)
	resp := doWasmReq(t, http.MethodPatch, srv.URL+"/admin/users/"+itoa(target)+"/wasm-quota", adminToken, body, "application/json")
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("status: %d, want 400", resp.StatusCode)
	}
}

func TestHandleAdminUnpublishWasm_RequiresAdmin(t *testing.T) {
	srv, s := newWasmTestServer(t)
	_, token := wasmTestUser(t, s, "alice")
	data := validWasmFixture(t)

	body, ct := multipartWasmRequest(t, data)
	createResp := doWasmReq(t, http.MethodPost, srv.URL+"/me/wasm-adapters", token, body, ct)
	var created struct {
		ID int64 `json:"id"`
	}
	json.NewDecoder(createResp.Body).Decode(&created)
	createResp.Body.Close()

	shareResp := doWasmReq(t, http.MethodPost, srv.URL+"/me/wasm-adapters/"+itoa(created.ID)+"/share", token, nil, "")
	var shared struct {
		Slug string `json:"slug"`
	}
	json.NewDecoder(shareResp.Body).Decode(&shared)
	shareResp.Body.Close()

	// non-admin caller -> requireAdmin's existing behavior (403/404)
	resp := doWasmReq(t, http.MethodDelete, srv.URL+"/admin/wasm/"+shared.Slug, token, nil, "")
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden && resp.StatusCode != http.StatusNotFound {
		t.Fatalf("status: %d, want 403 or 404", resp.StatusCode)
	}
}

func itoa(n int64) string {
	return strconv.FormatInt(n, 10)
}
