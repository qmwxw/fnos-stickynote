package model

import (
	"errors"
	"path/filepath"
	"testing"
	"time"

	"stickynote/database"
)

func initTreePinTestDB(t *testing.T) int64 {
	t.Helper()
	dbPath := filepath.Join(t.TempDir(), "tree_pin.db")
	if err := database.Init(dbPath, "2.7.1-tset1"); err != nil {
		t.Fatalf("database.Init: %v", err)
	}
	t.Cleanup(func() { database.Close() })
	res, err := database.DB.Exec(`INSERT INTO users (username, password_hash, role) VALUES ('u1', 'h', 'user')`)
	if err != nil {
		t.Fatalf("insert user: %v", err)
	}
	uid, _ := res.LastInsertId()
	return uid
}

func TestFolderThreeLevelsAndSiblingRules(t *testing.T) {
	uid := initTreePinTestDB(t)
	if MaxFoldersPerUser != 100 {
		t.Fatalf("MaxFoldersPerUser = %d, want 100", MaxFoldersPerUser)
	}

	tx, err := database.DB.Begin()
	if err != nil {
		t.Fatal(err)
	}
	l1Work, err := CreateFolderInParentTx(tx, uid, "工作", nil)
	if err != nil {
		t.Fatalf("create L1 work: %v", err)
	}
	l1Life, err := CreateFolderInParentTx(tx, uid, "生活", nil)
	if err != nil {
		t.Fatalf("create L1 life: %v", err)
	}
	// 不同父级下允许同名子文件夹
	l2WorkArch, err := CreateFolderInParentTx(tx, uid, "归档", &l1Work)
	if err != nil {
		t.Fatalf("create L2 work/archive: %v", err)
	}
	l2LifeArch, err := CreateFolderInParentTx(tx, uid, "归档", &l1Life)
	if err != nil {
		t.Fatalf("create L2 life/archive: %v", err)
	}
	// 同级重名拒绝
	if _, err := CreateFolderInParentTx(tx, uid, "归档", &l1Work); !errors.Is(err, ErrFolderNameExists) {
		t.Fatalf("same-level dup = %v, want ErrFolderNameExists", err)
	}
	// 3 级允许，4 级硬拦截
	l3, err := CreateFolderInParentTx(tx, uid, "2026", &l2WorkArch)
	if err != nil {
		t.Fatalf("create L3: %v", err)
	}
	if _, err := CreateFolderInParentTx(tx, uid, "Q4", &l3); !errors.Is(err, ErrFolderDepthExceeded) {
		t.Fatalf("L4 = %v, want ErrFolderDepthExceeded", err)
	}
	// 含子文件夹禁止删除
	if _, _, err := DeleteFolderTx(tx, l1Work, uid); !errors.Is(err, ErrFolderNotEmpty) {
		t.Fatalf("delete folder with child = %v, want ErrFolderNotEmpty", err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}

	// 同级排序不影响其他父级
	tx2, _ := database.DB.Begin()
	l2WorkB, err := CreateFolderInParentTx(tx2, uid, "项目", &l1Work)
	if err != nil {
		t.Fatalf("create L2 work/project: %v", err)
	}
	if err := tx2.Commit(); err != nil {
		t.Fatal(err)
	}
	if err := MoveFolder(l2WorkB, uid, "top"); err != nil {
		t.Fatalf("move L2 top: %v", err)
	}
	folders, err := ListFolders(uid)
	if err != nil {
		t.Fatalf("ListFolders: %v", err)
	}
	depthByID := map[int64]int{}
	sortByID := map[int64]int{}
	for _, f := range folders {
		if f.ID != nil {
			depthByID[*f.ID] = f.Depth
			sortByID[*f.ID] = f.SortOrder
		}
	}
	if depthByID[l1Work] != 1 || depthByID[l2WorkArch] != 2 || depthByID[l3] != 3 {
		t.Fatalf("depths unexpected: %+v", depthByID)
	}
	if sortByID[l2WorkB] != 1 || sortByID[l2WorkArch] != 2 || sortByID[l2LifeArch] != 1 {
		t.Fatalf("sibling sort orders unexpected: %+v", sortByID)
	}
}

func TestNotePinIsolationAndLifecycle(t *testing.T) {
	uid := initTreePinTestDB(t)
	tx, _ := database.DB.Begin()
	fParent, _ := CreateFolderInParentTx(tx, uid, "父夹", nil)
	fChild, _ := CreateFolderInParentTx(tx, uid, "子夹", &fParent)
	fGrand, _ := CreateFolderInParentTx(tx, uid, "孙夹", &fChild)
	tx.Commit()

	nNormal, err := CreateNoteInFolder(uid, "普通笔记", "<p>normal</p>", "", 0, &fChild)
	if err != nil {
		t.Fatal(err)
	}
	nPinned, err := CreateNoteInFolder(uid, "置顶笔记", "<p>pinned</p>", "", 0, &fChild)
	if err != nil {
		t.Fatal(err)
	}
	// 故意把普通笔记 updated_at 设到更晚，验证置顶笔记仍排第一且置顶不改 updated_at
	oldUpdated := time.Now().Add(-2 * time.Hour).UTC().Format("2006-01-02 15:04:05")
	_, _ = database.DB.Exec(`UPDATE notes SET updated_at = ? WHERE id = ?`, oldUpdated, nPinned.ID)
	beforePin, _ := GetNote(nPinned.ID, uid)

	txPin, _ := database.DB.Begin()
	changed, _, err := SetNotePinnedTx(txPin, nPinned.ID, uid, true)
	if err != nil || !changed {
		t.Fatalf("SetNotePinnedTx: changed=%v err=%v", changed, err)
	}
	if err := txPin.Commit(); err != nil {
		t.Fatal(err)
	}
	afterPin, _ := GetNote(nPinned.ID, uid)
	if !afterPin.IsPinned || !afterPin.UpdatedAt.Equal(beforePin.UpdatedAt) {
		t.Fatalf("pin mutated updated_at or failed: before=%v after=%v pinned=%v", beforePin.UpdatedAt, afterPin.UpdatedAt, afterPin.IsPinned)
	}

	// 1) 直属子夹 & 全部笔记：置顶排第一
	for _, tc := range []struct {
		name string
		fid  *int64
	}{
		{"all", nil},
		{"direct_child", &fChild},
	} {
		resp, err := ListNotes(uid, 1, 20, "", "", "updated_at", tc.fid)
		if err != nil {
			t.Fatalf("ListNotes(%s): %v", tc.name, err)
		}
		if len(resp.Notes) != 2 || resp.Notes[0].ID != nPinned.ID || !resp.Notes[0].IsPinned {
			t.Fatalf("ListNotes(%s) order unexpected: %+v", tc.name, resp.Notes)
		}
	}

	// 2) 非直属目录（父夹、孙夹、我的笔记）：严格不显示该置顶笔记
	zero := int64(0)
	for _, tc := range []struct {
		name string
		fid  *int64
	}{
		{"parent", &fParent},
		{"grandchild", &fGrand},
		{"default", &zero},
	} {
		resp, err := ListNotes(uid, 1, 20, "", "", "updated_at", tc.fid)
		if err != nil {
			t.Fatalf("ListNotes(%s): %v", tc.name, err)
		}
		if len(resp.Notes) != 0 {
			t.Fatalf("ListNotes(%s) leaked %d notes, want 0", tc.name, len(resp.Notes))
		}
	}

	// 3) 搜索路径 folder:父夹/子夹 精准命中
	byPath, err := ListNotes(uid, 1, 20, "folder:父夹/子夹", "", "updated_at", nil)
	if err != nil || len(byPath.Notes) != 2 {
		t.Fatalf("folder path search got len=%d err=%v", len(byPath.Notes), err)
	}

	// 4) 复制不置顶；移动保留置顶；软删清置顶
	txCopy, _ := database.DB.Begin()
	copyID, err := CopyNoteToFolderTx(txCopy, nPinned.ID, uid, &fParent, 0)
	if err != nil {
		t.Fatalf("CopyNoteToFolderTx: %v", err)
	}
	txCopy.Commit()
	copied, _ := GetNote(copyID, uid)
	if copied.IsPinned {
		t.Fatalf("copied note must not be pinned by default")
	}

	txMove, _ := database.DB.Begin()
	if err := MoveNoteToFolderTx(txMove, nPinned.ID, uid, &fGrand); err != nil {
		t.Fatalf("MoveNoteToFolderTx: %v", err)
	}
	txMove.Commit()
	moved, _ := GetNote(nPinned.ID, uid)
	if !moved.IsPinned || moved.FolderID == nil || *moved.FolderID != fGrand {
		t.Fatalf("moved note should keep pinned state: %+v", moved)
	}

	_ = nNormal
	if err := DeleteNote(nPinned.ID, uid); err != nil {
		t.Fatalf("DeleteNote: %v", err)
	}
	var trashedPin int
	if err := database.DB.QueryRow(`SELECT COALESCE(is_pinned, 0) FROM notes WHERE id = ?`, nPinned.ID).Scan(&trashedPin); err != nil || trashedPin != 0 {
		t.Fatalf("trashed note should clear is_pinned, got %d err=%v", trashedPin, err)
	}
}
