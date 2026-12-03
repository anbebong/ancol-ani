package main

import "testing"

func mustWasmAdapter(t *testing.T, st *Store, owner int64, path string) int64 {
	t.Helper()
	info := map[string]any{
		"name":        "Adapter",
		"description": "desc",
		"author":      "someone",
		"version":     "1.0.0",
	}
	id, err := st.CreateWasmAdapter(owner, path, 1234, info)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func mustPublicWasmAdapter(t *testing.T, st *Store, owner int64, path, slug string) int64 {
	t.Helper()
	id := mustWasmAdapter(t, st, owner, path)
	if err := st.ShareWasmAdapter(owner, id, slug, ""); err != nil {
		t.Fatal(err)
	}
	return id
}

func findWasmEntry(entries []PublicWasmEntry, slug string) *PublicWasmEntry {
	for i := range entries {
		if entries[i].Slug == slug {
			return &entries[i]
		}
	}
	return nil
}

func TestCreateWasmAdapter_EnforcesQuota(t *testing.T) {
	st := newTestStore(t)
	alice := mustUser(t, st, "alice")
	for i := int64(0); i < defaultWasmQuota; i++ {
		mustWasmAdapter(t, st, alice, "path-"+string(rune('a'+i)))
	}
	info := map[string]any{"name": "n", "description": "d", "author": "a", "version": "v"}
	if _, err := st.CreateWasmAdapter(alice, "one-too-many", 10, info); err != ErrQuota {
		t.Fatalf("expected ErrQuota, got %v", err)
	}
}

func TestListWasmAdapters_OwnerOnly(t *testing.T) {
	st := newTestStore(t)
	alice := mustUser(t, st, "alice")
	bob := mustUser(t, st, "bob")
	mustWasmAdapter(t, st, alice, "a1")
	mustWasmAdapter(t, st, alice, "a2")
	mustWasmAdapter(t, st, bob, "b1")

	list, total, err := st.ListWasmAdapters(alice, 10, 0)
	if err != nil {
		t.Fatal(err)
	}
	if total != 2 || len(list) != 2 {
		t.Fatalf("alice's list: %d items, total=%d", len(list), total)
	}

	list, total, err = st.ListWasmAdapters(bob, 10, 0)
	if err != nil {
		t.Fatal(err)
	}
	if total != 1 || len(list) != 1 {
		t.Fatalf("bob's list: %d items, total=%d", len(list), total)
	}
}

func TestDeleteWasmAdapter_NotOwner(t *testing.T) {
	st := newTestStore(t)
	alice := mustUser(t, st, "alice")
	bob := mustUser(t, st, "bob")
	id := mustWasmAdapter(t, st, alice, "a1")

	if _, err := st.DeleteWasmAdapter(bob, id); err != ErrNotFound {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
	list, total, err := st.ListWasmAdapters(alice, 10, 0)
	if err != nil {
		t.Fatal(err)
	}
	if total != 1 || len(list) != 1 {
		t.Fatalf("row should survive: total=%d", total)
	}
}

func TestDeleteWasmAdapter_ReturnsPathForCleanup(t *testing.T) {
	st := newTestStore(t)
	alice := mustUser(t, st, "alice")
	id := mustWasmAdapter(t, st, alice, "stored/path/a.wasm")

	path, err := st.DeleteWasmAdapter(alice, id)
	if err != nil {
		t.Fatal(err)
	}
	if path != "stored/path/a.wasm" {
		t.Fatalf("path: got %q want %q", path, "stored/path/a.wasm")
	}
}

func TestShareWasmAdapter_SetsPublicAndLogsHistory(t *testing.T) {
	st := newTestStore(t)
	alice := mustUser(t, st, "alice")
	id := mustWasmAdapter(t, st, alice, "a1")

	if err := st.ShareWasmAdapter(alice, id, "slug-a", ""); err != nil {
		t.Fatal(err)
	}

	var count int
	if err := st.db.Get(&count, `SELECT COUNT(*) FROM wasm_share_history WHERE adapter_id = ? AND unshared_at IS NULL`, id); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("share history rows: %d", count)
	}

	var isPublic bool
	if err := st.db.Get(&isPublic, `SELECT is_public FROM wasm_adapters WHERE id = ?`, id); err != nil {
		t.Fatal(err)
	}
	if !isPublic {
		t.Fatal("expected is_public = true")
	}
}

func TestUnshareWasmAdapter_ClosesHistoryRow(t *testing.T) {
	st := newTestStore(t)
	alice := mustUser(t, st, "alice")
	id := mustWasmAdapter(t, st, alice, "a1")

	if err := st.ShareWasmAdapter(alice, id, "slug-a", ""); err != nil {
		t.Fatal(err)
	}
	if err := st.UnshareWasmAdapter(alice, id); err != nil {
		t.Fatal(err)
	}

	var unsharedAt *string
	if err := st.db.Get(&unsharedAt, `SELECT unshared_at FROM wasm_share_history WHERE adapter_id = ? ORDER BY id DESC LIMIT 1`, id); err != nil {
		t.Fatal(err)
	}
	if unsharedAt == nil {
		t.Fatal("expected unshared_at to be set")
	}
}

func TestSetWasmStar_TogglesAndCounts(t *testing.T) {
	st := newTestStore(t)
	alice := mustUser(t, st, "alice")
	bob := mustUser(t, st, "bob")
	mustPublicWasmAdapter(t, st, alice, "a1", "slug-a")

	stars, starred, err := st.SetWasmStar(bob, "slug-a", true)
	if err != nil {
		t.Fatal(err)
	}
	if stars != 1 || !starred {
		t.Fatalf("star: stars=%d starred=%v", stars, starred)
	}

	stars, starred, err = st.SetWasmStar(bob, "slug-a", false)
	if err != nil {
		t.Fatal(err)
	}
	if stars != 0 || starred {
		t.Fatalf("unstar: stars=%d starred=%v", stars, starred)
	}
}

func TestListPublicWasm_FiltersByQ(t *testing.T) {
	st := newTestStore(t)
	alice := mustUser(t, st, "alice")
	id1 := mustWasmAdapter(t, st, alice, "a1")
	id2 := mustWasmAdapter(t, st, alice, "a2")
	if err := st.ShareWasmAdapter(alice, id1, "slug-1", ""); err != nil {
		t.Fatal(err)
	}
	if err := st.ShareWasmAdapter(alice, id2, "slug-2", ""); err != nil {
		t.Fatal(err)
	}
	// both share the same "Adapter" name set by mustWasmAdapter; rename one
	// via raw SQL so q can distinguish them (name is a snapshot set at
	// creation, not updatable through the Store API).
	if _, err := st.db.Exec(`UPDATE wasm_adapters SET name = 'Unique Name' WHERE id = ?`, id1); err != nil {
		t.Fatal(err)
	}

	list, total, err := st.ListPublicWasm(alice, 10, 0, "Unique", "")
	if err != nil {
		t.Fatal(err)
	}
	if total != 1 || len(list) != 1 || list[0].Slug != "slug-1" {
		t.Fatalf("filtered list: total=%d list=%+v", total, list)
	}
}

func TestListPublicWasm_SortsByStars(t *testing.T) {
	st := newTestStore(t)
	alice := mustUser(t, st, "alice")
	bob := mustUser(t, st, "bob")
	id1 := mustPublicWasmAdapter(t, st, alice, "a1", "slug-1")
	id2 := mustPublicWasmAdapter(t, st, alice, "a2", "slug-2")
	_ = id1
	// slug-2 gets a star, slug-1 does not - it should sort first with sort=stars.
	if _, _, err := st.SetWasmStar(bob, "slug-2", true); err != nil {
		t.Fatal(err)
	}
	_ = id2

	list, _, err := st.ListPublicWasm(alice, 10, 0, "", "stars")
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 || list[0].Slug != "slug-2" {
		t.Fatalf("expected slug-2 (more stars) first, got %+v", list)
	}
}

func TestDeleteUser_CascadesWasmAdaptersAndStars(t *testing.T) {
	st := newTestStore(t)
	alice := mustUser(t, st, "alice")
	bob := mustUser(t, st, "bob")
	id := mustPublicWasmAdapter(t, st, alice, "alice/a1.wasm", "slug-a")
	if _, _, err := st.SetWasmStar(bob, "slug-a", true); err != nil {
		t.Fatal(err)
	}

	if _, err := st.GetPublicWasmPath("slug-a"); err != nil {
		t.Fatalf("expected adapter to be servable before delete, got %v", err)
	}

	paths, err := st.DeleteUser(alice)
	if err != nil {
		t.Fatal(err)
	}
	if len(paths) != 1 || paths[0] != "alice/a1.wasm" {
		t.Fatalf("expected returned paths [alice/a1.wasm], got %v", paths)
	}

	if _, err := st.GetPublicWasmPath("slug-a"); err != ErrNotFound {
		t.Fatalf("expected ErrNotFound after deleting owner, got %v", err)
	}

	var starCount int64
	if err := st.db.Get(&starCount, `SELECT COUNT(*) FROM wasm_stars WHERE adapter_id = ?`, id); err != nil {
		t.Fatal(err)
	}
	if starCount != 0 {
		t.Fatalf("expected stars to be gone, got %d", starCount)
	}
}

func TestSetWasmQuota_NotFound(t *testing.T) {
	st := newTestStore(t)
	if err := st.SetWasmQuota(999999, 5); err != ErrNotFound {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}
