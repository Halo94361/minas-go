package nas

import (
	"context"
	"io"
	"net/http"
	"testing"
)

func TestGetSambaInfoAndAccounts(t *testing.T) {
	ca := newTestCA(t)
	handler := func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/cgi-bin/luci/netshare/get_samba_info":
			_, _ = io.WriteString(w, `{"code":0,"data":{"SMBv1":false,"ip":"192.168.56.100","name":"SmartStorage"}}`)
		case "/cgi-bin/luci/netshare/get_samba_account":
			_, _ = io.WriteString(w, `{"code":0,"data":{"account":[{"id":"1","username":"mine","password":"should-not-keep","share_dir":["/home/u1/pool0/data/BACKUP_DATA"],"status":"1"},{"id":"2","username":"other","status":0,"share_dir":[]}]}}`)
		default:
			http.NotFound(w, r)
		}
	}
	_, client := startTestServer(t, ca, handler)
	ctx := context.Background()

	info, err := client.GetSambaInfo(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if info.SMBv1 || info.IP != "192.168.56.100" || info.Name != "SmartStorage" {
		t.Fatalf("SambaInfo = %+v", info)
	}

	accounts, err := client.GetSambaAccounts(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(accounts) != 2 || !accounts[0].Enabled() || accounts[1].Enabled() {
		t.Fatalf("accounts enabled flags wrong: %+v", accounts)
	}
	if accounts[0].Username != "mine" || len(accounts[0].ShareDirs) != 1 {
		t.Fatalf("accounts[0] = %+v", accounts[0])
	}
}
