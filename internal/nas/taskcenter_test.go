package nas

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"testing"
)

func TestTaskCenterControlAndHistoryBodies(t *testing.T) {
	ca := newTestCA(t)
	seen := map[string]map[string]any{}
	_, client := startTestServer(t, ca, func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var decoded map[string]any
		_ = json.Unmarshal(body, &decoded)
		seen[r.URL.Path] = decoded
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"code":0,"data":{}}`)
	})
	ctx := context.Background()

	if err := client.CtrlTask(ctx, []string{" 7 ", "7", "8", ""}, TaskCmdPause); err != nil {
		t.Fatalf("CtrlTask pause error = %v", err)
	}
	body := seen["/cgi-bin/luci/taskcenter/ctrl_task"]
	if body["command"] != "pause" {
		t.Fatalf("ctrl_task command = %v", body["command"])
	}
	ids, _ := body["task_id"].([]any)
	if len(ids) != 2 || ids[0] != "7" || ids[1] != "8" {
		t.Fatalf("ctrl_task task_id = %v", ids)
	}
	if err := client.CtrlTask(ctx, []string{"7"}, "invalid"); err == nil {
		t.Fatal("CtrlTask accepted invalid command")
	}
	if err := client.CtrlTask(ctx, nil, TaskCmdCancel); err == nil {
		t.Fatal("CtrlTask accepted empty task IDs")
	}

	if err := client.DeleteTaskHistory(ctx, []string{"12", "13"}, ""); err != nil {
		t.Fatalf("DeleteTaskHistory by ids error = %v", err)
	}
	sel := seen["/cgi-bin/luci/taskcenter/delete_history"]["selector"].([]any)
	firstSel := sel[0].(map[string]any)
	if firstSel["key"] != "task_id" {
		t.Fatalf("delete_history by ids selector = %v", sel)
	}

	if err := client.DeleteTaskHistory(ctx, nil, "failed"); err != nil {
		t.Fatalf("DeleteTaskHistory by status error = %v", err)
	}
	sel = seen["/cgi-bin/luci/taskcenter/delete_history"]["selector"].([]any)
	if len(sel) != 2 || sel[0].(map[string]any)["key"] != "module" || sel[1].(map[string]any)["key"] != "status" {
		t.Fatalf("delete_history by status selector = %v", sel)
	}
	if err := client.DeleteTaskHistory(ctx, nil, "running"); err == nil {
		t.Fatal("DeleteTaskHistory accepted running as status clear")
	}
}
