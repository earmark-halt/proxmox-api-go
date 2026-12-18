package proxmox

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestSubmitTaskAndReadData(t *testing.T) {
	const id = "UPID:test:00001234:00000010:68000000:qmcreate:100:test@pve!test:"
	var received atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "PVEAPIToken=test@pve!test=placeholder" {
			t.Error("missing token header")
		}
		switch r.URL.Path {
		case "/nodes/test/qemu":
			if r.Method != "POST" || r.FormValue("vmid") != "100" || r.FormValue("start") != "0" {
				t.Error("wrong request")
			}
			received.Add(1)
			fmt.Fprintf(w, `{"data":%q}`, id)
		case "/nodes/test/tasks/" + id + "/status":
			if r.Method != "GET" {
				t.Error("expected GET")
			}
			fmt.Fprint(w, `{"data":{"exitstatus":"OK"}}`)
		case "/error":
			http.Error(w, "do not echo", http.StatusInternalServerError)
		case "/cancel":
			<-r.Context().Done()
		default:
			fmt.Fprint(w, `{"data":null}`)
		}
	}))
	defer server.Close()
	client, err := NewClient(server.URL, server.Client(), "", nil, "", 2)
	if err != nil {
		t.Fatal(err)
	}
	client.SetAPIToken("test@pve!test", "placeholder")
	ctx := context.Background()
	var seen []string
	client.ObserveTasks(func(s string) { seen = append(seen, s) })
	params := map[string]any{"vmid": 100, "start": false}
	got, err := client.SubmitTask(ctx, "/nodes/test/qemu", params)
	if err != nil || got != id || received.Load() != 1 || len(seen) > 0 {
		t.Fatalf("%q %v", got, err)
	}
	var data struct {
		ExitStatus string `json:"exitstatus"`
	}
	if err = client.ReadData(ctx, "/nodes/test/tasks/"+id+"/status", &data); err != nil || data.ExitStatus != "OK" {
		t.Fatalf("%v %v", data, err)
	}
	if _, err = client.PostWithTask(params, "/nodes/test/qemu"); err != nil || len(seen) != 1 || seen[0] != id {
		t.Fatalf("callback: %v %v", err, seen)
	}
	for _, p := range []string{"/null", "/error", "//host", "../invalid"} {
		if _, err = client.SubmitTask(ctx, p, nil); err == nil || strings.Contains(err.Error(), "do not echo") {
			t.Fatalf("%s: %v", p, err)
		}
	}
	timeout, cancel := context.WithTimeout(ctx, 100*time.Millisecond)
	defer cancel()
	if err = client.ReadData(timeout, "/cancel", &data); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal(err)
	}
	if _, err = client.SubmitTask(timeout, "/nodes/test/qemu", params); !errors.Is(err, context.DeadlineExceeded) || received.Load() != 2 {
		t.Fatal("cancelled submission sent")
	}
	if _, err = client.WaitForCompletion(map[string]any{"data": true}); err == nil {
		t.Fatal("accepted malformed task")
	}
}
