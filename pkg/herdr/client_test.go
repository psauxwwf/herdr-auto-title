package herdr

import (
	"encoding/json"
	"net"
	"path/filepath"
	"testing"
)

func TestClientRequestAndResponse(t *testing.T) {
	socket := filepath.Join(t.TempDir(), "socket")
	listener, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	done := make(chan error, 1)
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			done <- err
			return
		}
		defer conn.Close()
		var req struct {
			ID     string         `json:"id"`
			Method string         `json:"method"`
			Params map[string]any `json:"params"`
		}
		if err := json.NewDecoder(conn).Decode(&req); err != nil {
			done <- err
			return
		}
		if req.Method != "pane.current" || req.Params["caller_pane_id"] != "p1" {
			done <- &testError{}
			return
		}
		done <- json.NewEncoder(conn).Encode(map[string]any{
			"id":     req.ID,
			"result": map[string]any{"pane": map[string]any{"pane_id": "p1", "tab_id": "t1", "workspace_id": "w1"}},
		})
	}()
	pane, err := (Client{Socket: socket}).CallerPane("p1")
	if err != nil || pane.ID != "p1" || pane.TabID != "t1" {
		t.Fatalf("%+v: %v", pane, err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

type testError struct{}

func (*testError) Error() string { return "unexpected request" }
