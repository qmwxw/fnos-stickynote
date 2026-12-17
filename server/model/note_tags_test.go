package model

import (
	"errors"
	"path/filepath"
	"reflect"
	"testing"

	"stickynote/database"
)

func initTagsPinTestDB(t *testing.T) int64 {
	t.Helper()
	dbPath := filepath.Join(t.TempDir(), "tags_pin.db")
	if err := database.Init(dbPath, "2.7.2-1"); err != nil {
		t.Fatalf("database.Init: %v", err)
	}
	t.Cleanup(func() { database.Close() })
	res, err := database.DB.Exec(`INSERT INTO users (username, password_hash, role) VALUES ('u_tag', 'h', 'user')`)
	if err != nil {
		t.Fatalf("insert user: %v", err)
	}
	uid, _ := res.LastInsertId()
	return uid
}

func TestListNotesPinnedTotalAcrossPagination(t *testing.T) {
	uid := initTagsPinTestDB(t)
	// 创建 7 篇置顶笔记 + 4 篇普通笔记，验证 page_size=5 时 PinnedTotal 仍精确返回 7
	for i := 0; i < 7; i++ {
		n, err := CreateNote(uid, "置顶笔记", "<p>p</p>", "工作", 1000)
		if err != nil {
			t.Fatal(err)
		}
		tx, err := database.DB.Begin()
		if err != nil {
			t.Fatal(err)
		}
		if _, _, err := SetNotePinnedTx(tx, n.ID, uid, true); err != nil {
			t.Fatal(err)
		}
		if err := tx.Commit(); err != nil {
			t.Fatal(err)
		}
	}
	for i := 0; i < 4; i++ {
		if _, err := CreateNote(uid, "普通笔记", "<p>n</p>", "日常", 1000); err != nil {
			t.Fatal(err)
		}
	}

	resp, err := ListNotes(uid, 1, 5, "", "", "updated_at", nil)
	if err != nil {
		t.Fatalf("ListNotes: %v", err)
	}
	if resp.Total != 11 {
		t.Fatalf("Total = %d, want 11", resp.Total)
	}
	if resp.PinnedTotal != 7 {
		t.Fatalf("PinnedTotal = %d, want 7", resp.PinnedTotal)
	}
	if len(resp.Notes) != 5 {
		t.Fatalf("len(Notes) = %d, want 5", len(resp.Notes))
	}

	// 按标签筛选时 PinnedTotal 应同步反映该筛选条件下的置顶数
	respDaily, err := ListNotes(uid, 1, 20, "", "日常", "updated_at", nil)
	if err != nil {
		t.Fatalf("ListNotes tag=日常: %v", err)
	}
	if respDaily.Total != 4 || respDaily.PinnedTotal != 0 {
		t.Fatalf("tag=日常 got total=%d pinned=%d, want 4/0", respDaily.Total, respDaily.PinnedTotal)
	}
}

func TestTagSortRenameDeleteAndLockedFolderBoundary(t *testing.T) {
	uid := initTagsPinTestDB(t)

	// 建一个加密锁定文件夹
	txF, err := database.DB.Begin()
	if err != nil {
		t.Fatal(err)
	}
	lockedFID, err := CreateFolderInParentTx(txF, uid, "机密夹", nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := txF.Commit(); err != nil {
		t.Fatal(err)
	}
	if _, err := database.DB.Exec(`UPDATE note_folders SET is_encrypted = 1, encrypt_password_hash = 'hash' WHERE id = ?`, lockedFID); err != nil {
		t.Fatal(err)
	}

	// 可见普通笔记（含重复目标标签场景）
	n1, err := CreateNote(uid, "普通1", "<p>1</p>", "zeta, alpha", 1000)
	if err != nil {
		t.Fatal(err)
	}
	// 可见加密笔记（未解锁单篇加密笔记的标签仍可索引，且重命名/删除可同步更新）
	nEnc, err := CreateNote(uid, "加密1", "<p>secret</p>", "alpha, beta", 1000)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := database.DB.Exec(`UPDATE notes SET is_encrypted = 1, content = '', content_text = '', encrypted_content = 'cipher', encrypt_password_hash = 'h' WHERE id = ?`, nEnc.ID); err != nil {
		t.Fatal(err)
	}
	// 锁定文件夹内的笔记：标签不可被索引，且重命名/删除跳过它
	nLocked, err := CreateNoteInFolder(uid, "锁夹笔记", "<p>locked</p>", "alpha, secretTag", 1000, &lockedFID)
	if err != nil {
		t.Fatal(err)
	}

	// 1. GetAllTags 按 user_tags.sort_order 稳定排序（写入顺序 zeta → alpha → beta）+ 含加密笔记标签 + 排除锁定文件夹专属标签
	tags, err := GetAllTags(uid)
	if err != nil {
		t.Fatalf("GetAllTags: %v", err)
	}
	wantTags := []string{"zeta", "alpha", "beta"}
	if !reflect.DeepEqual(tags, wantTags) {
		t.Fatalf("GetAllTags = %v, want %v", tags, wantTags)
	}

	// 2. RenameTagTx：alpha -> beta（nEnc 已有 beta 自动去重；nLocked 在锁夹内不受影响；updated_at 不动）
	before1, _ := GetNote(n1.ID, uid)
	txR, err := database.DB.Begin()
	if err != nil {
		t.Fatal(err)
	}
	affected, err := RenameTagTx(txR, uid, "alpha", "beta")
	if err != nil {
		t.Fatalf("RenameTagTx: %v", err)
	}
	if err := txR.Commit(); err != nil {
		t.Fatal(err)
	}
	if len(affected) != 2 {
		t.Fatalf("RenameTagTx affected = %v, want 2 notes", affected)
	}
	after1, _ := GetNote(n1.ID, uid)
	afterEnc, _ := GetNote(nEnc.ID, uid)
	afterLocked, _ := GetNote(nLocked.ID, uid)
	if after1.Tags != "zeta, beta" {
		t.Fatalf("n1.Tags = %q, want %q", after1.Tags, "zeta, beta")
	}
	if !after1.UpdatedAt.Equal(before1.UpdatedAt) {
		t.Fatalf("RenameTagTx should not modify updated_at: before=%v after=%v", before1.UpdatedAt, after1.UpdatedAt)
	}
	if afterEnc.Tags != "beta" {
		t.Fatalf("nEnc.Tags = %q, want deduped %q", afterEnc.Tags, "beta")
	}
	if afterLocked.Tags != "alpha, secretTag" {
		t.Fatalf("locked folder note tags mutated: %q", afterLocked.Tags)
	}

	// 3. DeleteTagTx：删除 beta（保留笔记，只去标签；非法标签名返回 ErrInvalidTag）
	txBad, _ := database.DB.Begin()
	if _, err := DeleteTagTx(txBad, uid, "a,b"); !errors.Is(err, ErrInvalidTag) {
		t.Fatalf("DeleteTagTx comma err = %v, want ErrInvalidTag", err)
	}
	txBad.Rollback()

	txD, err := database.DB.Begin()
	if err != nil {
		t.Fatal(err)
	}
	delAffected, err := DeleteTagTx(txD, uid, "beta")
	if err != nil {
		t.Fatalf("DeleteTagTx: %v", err)
	}
	if err := txD.Commit(); err != nil {
		t.Fatal(err)
	}
	if len(delAffected) != 2 {
		t.Fatalf("DeleteTagTx affected = %v, want 2", delAffected)
	}
	tagsAfter, err := GetAllTags(uid)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(tagsAfter, []string{"zeta"}) {
		t.Fatalf("GetAllTags after delete = %v, want [zeta]", tagsAfter)
	}
}

func TestUserTagCreateMoveEmptyRenameDeleteAndCatalog(t *testing.T) {
	uid := initTagsPinTestDB(t)

	// 1. 新建 3 个独立空标签
	for _, name := range []string{"工作", "学习", "生活"} {
		tx, err := database.DB.Begin()
		if err != nil {
			t.Fatal(err)
		}
		got, err := CreateTagTx(tx, uid, " "+name+" ")
		if err != nil {
			tx.Rollback()
			t.Fatalf("CreateTagTx(%s): %v", name, err)
		}
		if got != name {
			tx.Rollback()
			t.Fatalf("CreateTagTx got %q, want %q", got, name)
		}
		if err := tx.Commit(); err != nil {
			t.Fatal(err)
		}
	}

	// 同名重复新建返回 ErrTagExists
	txDup, _ := database.DB.Begin()
	if _, err := CreateTagTx(txDup, uid, "工作"); !errors.Is(err, ErrTagExists) {
		t.Fatalf("duplicate CreateTagTx err = %v, want ErrTagExists", err)
	}
	txDup.Rollback()

	// 2. 排序：top / down / bottom / up
	move := func(tag, pos string) []string {
		tx, err := database.DB.Begin()
		if err != nil {
			t.Fatal(err)
		}
		out, err := MoveTagTx(tx, uid, tag, pos)
		if err != nil {
			tx.Rollback()
			t.Fatalf("MoveTagTx(%s, %s): %v", tag, pos, err)
		}
		if err := tx.Commit(); err != nil {
			t.Fatal(err)
		}
		return out
	}
	if got := move("生活", "top"); !reflect.DeepEqual(got, []string{"生活", "工作", "学习"}) {
		t.Fatalf("top got %v", got)
	}
	if got := move("生活", "down"); !reflect.DeepEqual(got, []string{"工作", "生活", "学习"}) {
		t.Fatalf("down got %v", got)
	}
	if got := move("工作", "bottom"); !reflect.DeepEqual(got, []string{"生活", "学习", "工作"}) {
		t.Fatalf("bottom got %v", got)
	}
	if got := move("工作", "up"); !reflect.DeepEqual(got, []string{"生活", "工作", "学习"}) {
		t.Fatalf("up got %v", got)
	}

	// 不存在的标签返回 ErrTagNotFound
	txNF, _ := database.DB.Begin()
	if _, err := MoveTagTx(txNF, uid, "不存在", "up"); !errors.Is(err, ErrTagNotFound) {
		t.Fatalf("MoveTagTx missing err = %v, want ErrTagNotFound", err)
	}
	txNF.Rollback()

	// 3. 空显式标签支持重命名且保留排序位次
	txRen, _ := database.DB.Begin()
	if _, err := RenameTagTx(txRen, uid, "工作", "项目"); err != nil {
		txRen.Rollback()
		t.Fatalf("RenameTagTx empty tag: %v", err)
	}
	if err := txRen.Commit(); err != nil {
		t.Fatal(err)
	}
	tags, err := GetAllTags(uid)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(tags, []string{"生活", "项目", "学习"}) {
		t.Fatalf("after empty rename = %v, want [生活 项目 学习]", tags)
	}

	// 4. 空显式标签支持删除
	txDel, _ := database.DB.Begin()
	if _, err := DeleteTagTx(txDel, uid, "项目"); err != nil {
		txDel.Rollback()
		t.Fatalf("DeleteTagTx empty tag: %v", err)
	}
	if err := txDel.Commit(); err != nil {
		t.Fatal(err)
	}
	tags, _ = GetAllTags(uid)
	if !reflect.DeepEqual(tags, []string{"生活", "学习"}) {
		t.Fatalf("after empty delete = %v, want [生活 学习]", tags)
	}

	// 5. Export + ApplyTagCatalogTx 往返一致
	txExp, _ := database.DB.Begin()
	entries, err := ExportUserTagCatalogTx(txExp, uid)
	txExp.Rollback()
	if err != nil || len(entries) != 2 {
		t.Fatalf("ExportUserTagCatalogTx = %v, %v", entries, err)
	}
	reversed := append(entries[1:], entries[0])
	txApp, _ := database.DB.Begin()
	if err := ApplyTagCatalogTx(txApp, uid, reversed); err != nil {
		txApp.Rollback()
		t.Fatal(err)
	}
	if err := txApp.Commit(); err != nil {
		t.Fatal(err)
	}
	tags, _ = GetAllTags(uid)
	if !reflect.DeepEqual(tags, []string{"学习", "生活"}) {
		t.Fatalf("after ApplyTagCatalogTx = %v, want [学习 生活]", tags)
	}
}
