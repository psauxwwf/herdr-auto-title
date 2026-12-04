package herdr

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"time"
)

type Pane struct {
	ID            string `json:"pane_id"`
	TabID         string `json:"tab_id"`
	WorkspaceID   string `json:"workspace_id"`
	CWD           string `json:"cwd"`
	ForegroundCWD string `json:"foreground_cwd"`
}

type Tab struct {
	ID          string `json:"tab_id"`
	WorkspaceID string `json:"workspace_id"`
	Label       string `json:"label"`
	PaneCount   int    `json:"pane_count"`
}

type Workspace struct {
	ID string `json:"workspace_id"`
}

type Client struct{ Socket string }

func (c Client) call(method string, params any, result any) error {
	if c.Socket == "" {
		return errors.New("HERDR_SOCKET_PATH is required")
	}
	conn, err := net.DialTimeout("unix", c.Socket, time.Second)
	if err != nil {
		return fmt.Errorf("connect to Herdr: %w", err)
	}
	defer conn.Close()
	if err := conn.SetDeadline(time.Now().Add(2 * time.Second)); err != nil {
		return err
	}
	request := struct {
		ID     string `json:"id"`
		Method string `json:"method"`
		Params any    `json:"params"`
	}{"auto-title", method, params}
	if err := json.NewEncoder(conn).Encode(request); err != nil {
		return fmt.Errorf("%s request: %w", method, err)
	}
	var response struct {
		ID     string          `json:"id"`
		Result json.RawMessage `json:"result"`
		Error  *struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.NewDecoder(conn).Decode(&response); err != nil {
		return fmt.Errorf("%s response: %w", method, err)
	}
	if response.ID != request.ID {
		return fmt.Errorf("%s: unexpected response id", method)
	}
	if response.Error != nil {
		return fmt.Errorf("%s: %s: %s", method, response.Error.Code, response.Error.Message)
	}
	if len(response.Result) == 0 || string(response.Result) == "null" {
		return fmt.Errorf("%s: missing result", method)
	}
	if result != nil {
		if err := json.Unmarshal(response.Result, result); err != nil {
			return fmt.Errorf("%s result: %w", method, err)
		}
	}
	return nil
}

func (c Client) CallerPane(id string) (Pane, error) {
	var result struct {
		Pane Pane `json:"pane"`
	}
	err := c.call("pane.current", map[string]any{"caller_pane_id": id}, &result)
	if err == nil && (result.Pane.ID == "" || result.Pane.TabID == "" || result.Pane.WorkspaceID == "") {
		err = errors.New("incomplete caller pane")
	}
	return result.Pane, err
}

func (c Client) Workspaces() ([]Workspace, error) {
	var result struct {
		Workspaces []Workspace `json:"workspaces"`
	}
	err := c.call("workspace.list", map[string]any{}, &result)
	if err == nil && result.Workspaces == nil {
		err = errors.New("missing workspace list")
	}
	return result.Workspaces, err
}

func (c Client) Tabs(workspace string) ([]Tab, error) {
	var result struct {
		Tabs []Tab `json:"tabs"`
	}
	err := c.call("tab.list", map[string]any{"workspace_id": workspace}, &result)
	if err == nil && result.Tabs == nil {
		err = errors.New("missing tab list")
	}
	return result.Tabs, err
}

func (c Client) RenameTab(id, label string) error {
	return c.call("tab.rename", map[string]any{"tab_id": id, "label": label}, nil)
}

func (c Client) RenamePane(id, label string) error {
	return c.call("pane.rename", map[string]any{"pane_id": id, "label": label}, nil)
}

func (c Client) CreateTab(workspace, cwd, label string) (Tab, Pane, error) {
	params := map[string]any{"workspace_id": workspace, "label": label, "focus": false}
	if cwd != "" {
		params["cwd"] = cwd
	}
	var result struct {
		Tab      Tab  `json:"tab"`
		RootPane Pane `json:"root_pane"`
	}
	err := c.call("tab.create", params, &result)
	if err == nil && (result.Tab.ID == "" || result.RootPane.ID == "") {
		err = errors.New("incomplete created tab")
	}
	return result.Tab, result.RootPane, err
}

func (c Client) MoveTab(id string, index int) error {
	return c.call("tab.move", map[string]any{"tab_id": id, "insert_index": index}, nil)
}

func (c Client) FocusTab(id string) error {
	return c.call("tab.focus", map[string]any{"tab_id": id}, nil)
}

func (c Client) ClosePane(id string) error {
	return c.call("pane.close", map[string]any{"pane_id": id}, nil)
}
