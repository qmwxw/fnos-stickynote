package sync

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"stickynote/model"
	"stickynote/syncspec"
)

func TestPushTagCatalogRoundTrip(t *testing.T) {
	r := setupSyncDB(t)

	payload, _ := json.Marshal(syncspec.TagCatalogPayload{
		Entries: []syncspec.TagCatalogEntry{
			{Name: "工作", SortOrder: 0, IsExplicit: true},
			{Name: "生活", SortOrder: 1, IsExplicit: true},
		},
	})
	res := doPush(t, r, "devA", PushOp{
		OpID:       "tag-cat-1",
		EntityType: syncspec.EntityTypeTagCatalog,
		Operation:  syncspec.OperationUpdate,
		Payload:    payload,
	})
	if len(res) != 1 || res[0].Code != CodeAcked {
		t.Fatalf("push TAG_CATALOG got %+v", res)
	}
	if countEntityChanges(t, syncspec.EntityTypeTagCatalog) != 1 {
		t.Fatal("expected 1 TAG_CATALOG change event")
	}
	tags, err := model.GetAllTags(1)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(tags, []string{"工作", "生活"}) {
		t.Fatalf("GetAllTags = %v, want [工作 生活]", tags)
	}

	// 同批出现两个 TAG_CATALOG 应触发批内去重 400
	body, _ := json.Marshal(PushRequest{
		DeviceID: "devA",
		Ops: []PushOp{
			{OpID: "tag-dup-1", EntityType: syncspec.EntityTypeTagCatalog, Operation: syncspec.OperationUpdate, Payload: payload},
			{OpID: "tag-dup-2", EntityType: syncspec.EntityTypeTagCatalog, Operation: syncspec.OperationUpdate, Payload: payload},
		},
	})
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/sync/push", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w, req)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("duplicate TAG_CATALOG batch got %d, want 400", w.Code)
	}
}
