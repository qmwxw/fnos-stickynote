package synclocal

import (
	"testing"
)

func TestFolderTreeAndPinnedNoteConvergence(t *testing.T) {
	ts := newServer(t)
	a := newStore(t)
	b := newStore(t)

	// 设备 A 离线连续建 1 级 → 2 级 → 3 级文件夹 + 置顶笔记
	r1, err := a.Exec(`INSERT INTO note_folders (user_id, parent_id, name, sort_order, sync_id, version) VALUES (1, NULL, '一级', 1, 'f-l1', 0)`)
	if err != nil {
		t.Fatal(err)
	}
	id1, _ := r1.LastInsertId()
	if err := EnqueueFolderOp(a, id1, "CREATE"); err != nil {
		t.Fatal(err)
	}

	r2, err := a.Exec(`INSERT INTO note_folders (user_id, parent_id, name, sort_order, sync_id, version) VALUES (1, ?, '二级', 1, 'f-l2', 0)`, id1)
	if err != nil {
		t.Fatal(err)
	}
	id2, _ := r2.LastInsertId()
	if err := EnqueueFolderOp(a, id2, "CREATE"); err != nil {
		t.Fatal(err)
	}

	r3, err := a.Exec(`INSERT INTO note_folders (user_id, parent_id, name, sort_order, sync_id, version) VALUES (1, ?, '三级', 1, 'f-l3', 0)`, id2)
	if err != nil {
		t.Fatal(err)
	}
	id3, _ := r3.LastInsertId()
	if err := EnqueueFolderOp(a, id3, "CREATE"); err != nil {
		t.Fatal(err)
	}

	rn, err := a.Exec(`INSERT INTO notes (user_id, title, content, content_text, folder_id, is_pinned, pinned_at, sync_id, version)
		VALUES (1, '置顶测试', '<p>ok</p>', 'ok', ?, 1, CURRENT_TIMESTAMP, 'n-pin-1', 0)`, id3)
	if err != nil {
		t.Fatal(err)
	}
	nid, _ := rn.LastInsertId()
	if err := EnqueueNoteOp(a, nid, "CREATE"); err != nil {
		t.Fatal(err)
	}

	// 逐轮推进直到 A 全部推送收敛（父→子→孙→笔记按依赖顺序依次落服务端）
	for i := 0; i < 6; i++ {
		mustSync(t, a, ts, "dev-A")
	}
	var pend int
	_ = a.QueryRow(`SELECT COUNT(*) FROM sync_outbox WHERE status IN ('PENDING','SENDING','FAILED')`).Scan(&pend)
	if pend != 0 {
		t.Fatalf("expected 0 pending ops on A, got %d", pend)
	}

	// 设备 B 拉取并验证 3 级父子关系 + 笔记置顶态完整还原
	mustSync(t, b, ts, "dev-B")
	var b1, b2, b3, b2Parent, b3Parent int64
	if err := b.QueryRow(`SELECT id FROM note_folders WHERE sync_id='f-l1'`).Scan(&b1); err != nil {
		t.Fatalf("B missing f-l1: %v", err)
	}
	if err := b.QueryRow(`SELECT id, COALESCE(parent_id, 0) FROM note_folders WHERE sync_id='f-l2'`).Scan(&b2, &b2Parent); err != nil {
		t.Fatalf("B missing f-l2: %v", err)
	}
	if err := b.QueryRow(`SELECT id, COALESCE(parent_id, 0) FROM note_folders WHERE sync_id='f-l3'`).Scan(&b3, &b3Parent); err != nil {
		t.Fatalf("B missing f-l3: %v", err)
	}
	if b2Parent != b1 || b3Parent != b2 {
		t.Fatalf("B parent chain broken: b1=%d b2=%d(p=%d) b3=%d(p=%d)", b1, b2, b2Parent, b3, b3Parent)
	}
	var noteFolder int64
	var isPinned int
	if err := b.QueryRow(`SELECT COALESCE(folder_id, 0), COALESCE(is_pinned, 0) FROM notes WHERE sync_id='n-pin-1'`).Scan(&noteFolder, &isPinned); err != nil {
		t.Fatalf("B missing n-pin-1: %v", err)
	}
	if noteFolder != b3 || isPinned != 1 {
		t.Fatalf("B note unexpected: folder_id=%d(want %d) is_pinned=%d(want 1)", noteFolder, b3, isPinned)
	}
}
