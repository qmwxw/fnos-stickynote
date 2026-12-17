package handler

import (
	"encoding/json"
	"net/http"
	"testing"

	"stickynote/model"
)

func TestTagRenameDeleteAndPinnedTotalHandlers(t *testing.T) {
	cleanup := setupNoteDB(t)
	defer cleanup()

	if _, err := model.RegisterUser("tag_user", "Passw0rd!2026", "", ""); err != nil {
		t.Fatal(err)
	}
	n1, err := model.CreateNote(1, "笔记A", "<p>a</p>", "旧标签, 保留", 1000)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := model.CreateNote(1, "笔记B", "<p>b</p>", "旧标签", 1000); err != nil {
		t.Fatal(err)
	}

	// 置顶 n1，验证 GET /api/notes 返回 pinned_total = 1
	cPin, wPin := newNoteContext("PUT", "/api/notes/1/pin", `{"is_pinned":true}`)
	cPin.Params = append(cPin.Params, struct{ Key, Value string }{Key: "id", Value: "1"})
	PinNote(cPin)
	if wPin.Code != http.StatusOK {
		t.Fatalf("PinNote got %d: %s", wPin.Code, wPin.Body.String())
	}

	cList, wList := newNoteContext("GET", "/api/notes?page=1&page_size=1", "")
	ListNotes(cList)
	if wList.Code != http.StatusOK {
		t.Fatalf("ListNotes got %d: %s", wList.Code, wList.Body.String())
	}
	var listResp struct {
		Total       int `json:"total"`
		PinnedTotal int `json:"pinned_total"`
	}
	if err := json.Unmarshal(wList.Body.Bytes(), &listResp); err != nil {
		t.Fatal(err)
	}
	if listResp.Total != 2 || listResp.PinnedTotal != 1 {
		t.Fatalf("ListNotes total=%d pinned_total=%d, want 2/1", listResp.Total, listResp.PinnedTotal)
	}

	// PUT /api/notes/tags 重命名标签
	cRen, wRen := newNoteContext("PUT", "/api/notes/tags", `{"old_tag":"旧标签","new_tag":"新标签"}`)
	RenameTag(cRen)
	if wRen.Code != http.StatusOK {
		t.Fatalf("RenameTag got %d: %s", wRen.Code, wRen.Body.String())
	}
	updatedN1, _ := model.GetNote(n1.ID, 1)
	if updatedN1.Tags != "新标签, 保留" {
		t.Fatalf("after rename n1.Tags = %q, want %q", updatedN1.Tags, "新标签, 保留")
	}

	// 非法标签名返回 400
	cBad, wBad := newNoteContext("PUT", "/api/notes/tags", `{"old_tag":"新标签","new_tag":"a,b"}`)
	RenameTag(cBad)
	if wBad.Code != http.StatusBadRequest {
		t.Fatalf("RenameTag invalid got %d, want 400", wBad.Code)
	}

	// DELETE /api/notes/tags 删除标签
	cDel, wDel := newNoteContext("DELETE", "/api/notes/tags", `{"tag":"新标签"}`)
	DeleteTag(cDel)
	if wDel.Code != http.StatusOK {
		t.Fatalf("DeleteTag got %d: %s", wDel.Code, wDel.Body.String())
	}
	tags, _ := model.GetAllTags(1)
	if len(tags) != 1 || tags[0] != "保留" {
		t.Fatalf("GetAllTags after delete = %v, want [保留]", tags)
	}

	// POST /api/notes/tags 新建独立标签（201 / 重复 409 / 非法 400）
	cNew, wNew := newNoteContext("POST", "/api/notes/tags", `{"name":"项目"}`)
	CreateTag(cNew)
	if wNew.Code != http.StatusCreated {
		t.Fatalf("CreateTag got %d: %s", wNew.Code, wNew.Body.String())
	}
	cDup, wDup := newNoteContext("POST", "/api/notes/tags", `{"name":"项目"}`)
	CreateTag(cDup)
	if wDup.Code != http.StatusConflict {
		t.Fatalf("CreateTag dup got %d, want 409", wDup.Code)
	}
	cBadNew, wBadNew := newNoteContext("POST", "/api/notes/tags", `{"name":"a,b"}`)
	CreateTag(cBadNew)
	if wBadNew.Code != http.StatusBadRequest {
		t.Fatalf("CreateTag invalid got %d, want 400", wBadNew.Code)
	}

	// PUT /api/notes/tags/move 调整顺序（200 / 不存在 404 / 非法位置 400）
	cMove, wMove := newNoteContext("PUT", "/api/notes/tags/move", `{"tag":"项目","position":"top"}`)
	MoveTag(cMove)
	if wMove.Code != http.StatusOK {
		t.Fatalf("MoveTag got %d: %s", wMove.Code, wMove.Body.String())
	}
	var moveResp struct {
		Tags []string `json:"tags"`
	}
	if err := json.Unmarshal(wMove.Body.Bytes(), &moveResp); err != nil {
		t.Fatal(err)
	}
	if len(moveResp.Tags) != 2 || moveResp.Tags[0] != "项目" || moveResp.Tags[1] != "保留" {
		t.Fatalf("MoveTag tags = %v, want [项目 保留]", moveResp.Tags)
	}
	cNF, wNF := newNoteContext("PUT", "/api/notes/tags/move", `{"tag":"不存在","position":"up"}`)
	MoveTag(cNF)
	if wNF.Code != http.StatusNotFound {
		t.Fatalf("MoveTag missing got %d, want 404", wNF.Code)
	}
	cBadPos, wBadPos := newNoteContext("PUT", "/api/notes/tags/move", `{"tag":"项目","position":"sideways"}`)
	MoveTag(cBadPos)
	if wBadPos.Code != http.StatusBadRequest {
		t.Fatalf("MoveTag bad position got %d, want 400", wBadPos.Code)
	}
}
