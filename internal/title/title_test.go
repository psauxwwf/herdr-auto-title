package title

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"herdr-auto-title/pkg/herdr"
)

type fakeAPI struct {
	pane       herdr.Pane
	workspaces []herdr.Workspace
	tabs       map[string][]herdr.Tab
	paneNames  map[string]string
	moves      []int
	focused    string
	closed     string
}

func (f *fakeAPI) CallerPane(string) (herdr.Pane, error)  { return f.pane, nil }
func (f *fakeAPI) Workspaces() ([]herdr.Workspace, error) { return f.workspaces, nil }
func (f *fakeAPI) Tabs(ws string) ([]herdr.Tab, error) {
	return append([]herdr.Tab{}, f.tabs[ws]...), nil
}
func (f *fakeAPI) RenameTab(id, label string) error {
	for ws, tabs := range f.tabs {
		for i := range tabs {
			if tabs[i].ID == id {
				tabs[i].Label = label
				f.tabs[ws] = tabs
				return nil
			}
		}
	}
	return errors.New("tab not found")
}
func (f *fakeAPI) RenamePane(id, label string) error { f.paneNames[id] = label; return nil }
func (f *fakeAPI) CreateTab(ws, cwd, label string) (herdr.Tab, herdr.Pane, error) {
	tab := herdr.Tab{ID: "tnew", WorkspaceID: ws, Label: label, PaneCount: 1}
	pane := herdr.Pane{ID: "pnew", TabID: tab.ID, WorkspaceID: ws, CWD: cwd}
	f.tabs[ws] = append(f.tabs[ws], tab)
	return tab, pane, nil
}
func (f *fakeAPI) MoveTab(id string, index int) error {
	f.moves = append(f.moves, index)
	for ws, tabs := range f.tabs {
		for i, tab := range tabs {
			if tab.ID == id {
				tabs = append(tabs[:i], tabs[i+1:]...)
				tabs = append(tabs, herdr.Tab{})
				copy(tabs[index+1:], tabs[index:])
				tabs[index] = tab
				f.tabs[ws] = tabs
				return nil
			}
		}
	}
	return errors.New("tab not found")
}
func (f *fakeAPI) FocusTab(id string) error  { f.focused = id; return nil }
func (f *fakeAPI) ClosePane(id string) error { f.closed = id; return nil }

func example() (*fakeAPI, *State) {
	return &fakeAPI{
		pane:       herdr.Pane{ID: "p1", TabID: "t1", WorkspaceID: "w1", CWD: "/work/project"},
		workspaces: []herdr.Workspace{{ID: "w1"}},
		tabs: map[string][]herdr.Tab{"w1": {
			{ID: "t1", WorkspaceID: "w1", Label: "1: old", PaneCount: 1},
			{ID: "t2", WorkspaceID: "w1", Label: "2: logs", PaneCount: 1},
		}},
		paneNames: map[string]string{},
	}, &State{}
}

func TestFormat(t *testing.T) {
	if got := Sanitize(" \tкоманда\nфайл\r\x1b "); got != "команда файл" {
		t.Fatalf("sanitize: %q", got)
	}
	label := strings.Repeat("я", 40)
	if got := Format(12, label); len([]rune(got)) != 32 || !strings.HasPrefix(got, "12: ") {
		t.Fatalf("format: %q", got)
	}
}

func TestUpdateMoveAndRestore(t *testing.T) {
	api, state := example()
	if err := Update(api, state, "p1", "git status\n--short"); err != nil {
		t.Fatal(err)
	}
	if api.paneNames["p1"] != "git status --short" || api.tabs["w1"][0].Label != "1: git status --short" {
		t.Fatalf("update failed: %+v %+v", api.paneNames, api.tabs)
	}
	tabs := api.tabs["w1"]
	tabs[0], tabs[1] = tabs[1], tabs[0]
	api.tabs["w1"] = tabs
	if err := RefreshAll(api, state); err != nil {
		t.Fatal(err)
	}
	if api.tabs["w1"][0].Label != "1: logs" || api.tabs["w1"][1].Label != "2: git status --short" {
		t.Fatalf("move: %+v", api.tabs["w1"])
	}
	api.tabs["w1"][1].Label = "manual override"
	if err := RefreshAll(api, state); err != nil {
		t.Fatal(err)
	}
	if got := api.tabs["w1"][1].Label; got != "2: git status --short" {
		t.Fatalf("restore: %q", got)
	}
}

func TestNewTabAndStaleContext(t *testing.T) {
	api, state := example()
	ctx := ActionContext{PaneID: "p1", TabID: "t1", WorkspaceID: "w1"}
	if err := NewTab(api, state, ctx); err != nil {
		t.Fatal(err)
	}
	if api.focused != "tnew" || len(api.moves) != 1 || api.moves[0] != 1 || api.paneNames["pnew"] != "project" {
		t.Fatalf("bad creation: %+v", api)
	}
	if got := api.tabs["w1"][1].Label; got != "2: project" {
		t.Fatalf("new label: %q", got)
	}
	ctx.TabID = "stale"
	if err := ClosePane(api, state, ctx); err == nil || api.closed != "" {
		t.Fatal("stale context must not close a pane")
	}
}

func TestCloseAndCleanup(t *testing.T) {
	api, state := example()
	ctx := ActionContext{PaneID: "p1", TabID: "t1", WorkspaceID: "w1"}
	if err := ClosePane(api, state, ctx); err != nil || api.closed != "p1" {
		t.Fatalf("close: %v, %s", err, api.closed)
	}
	state.Labels["dead"] = "obsolete"
	if err := RefreshAll(api, state); err != nil {
		t.Fatal(err)
	}
	if _, ok := state.Labels["dead"]; ok {
		t.Fatal("stale tab state retained")
	}
}

func TestStoreSerializesUpdates(t *testing.T) {
	store := Store{Dir: filepath.Join(t.TempDir(), "store")}
	const workers = 25
	var wg sync.WaitGroup
	errs := make(chan error, workers)
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			errs <- store.WithState(func(s *State) error {
				ensureState(s)
				s.Labels[fmt.Sprint(i)] = "label"
				return nil
			})
		}(i)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	if err := store.WithState(func(s *State) error {
		if len(s.Labels) != workers {
			return fmt.Errorf("got %d labels", len(s.Labels))
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}
