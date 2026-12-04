package title

import (
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"unicode"

	"herdr-auto-title/pkg/herdr"
)

type API interface {
	CallerPane(string) (herdr.Pane, error)
	Workspaces() ([]herdr.Workspace, error)
	Tabs(string) ([]herdr.Tab, error)
	RenameTab(string, string) error
	RenamePane(string, string) error
	CreateTab(string, string, string) (herdr.Tab, herdr.Pane, error)
	MoveTab(string, int) error
	FocusTab(string) error
	ClosePane(string) error
}

// State is session-specific. Labels are stored without the tab number so they
// can be restored even when a tab is renamed or moved.
type State struct {
	Labels map[string]string `json:"labels"`
}

var numbered = regexp.MustCompile(`^[0-9]+: `)

func Sanitize(s string) string {
	s = strings.Map(func(r rune) rune {
		switch r {
		case '\n', '\r', '\t':
			return ' '
		}
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, s)
	return strings.TrimSpace(s)
}

func Truncate(s string) string {
	runes := []rune(s)
	if len(runes) > 32 {
		return string(runes[:32])
	}
	return s
}

func Format(number int, label string) string {
	return Truncate(strconv.Itoa(number) + ": " + Sanitize(label))
}

func ensureState(s *State) {
	if s.Labels == nil {
		s.Labels = make(map[string]string)
	}
}

// RefreshAll obtains the authoritative order every time, never trusting an
// event's potentially stale list. Events for tab.renamed are not subscribed.
func RefreshAll(api API, state *State) error {
	ensureState(state)
	workspaces, err := api.Workspaces()
	if err != nil {
		return err
	}
	live := make(map[string]bool)
	var errs []error
	for _, ws := range workspaces {
		tabs, err := api.Tabs(ws.ID)
		if err != nil {
			// Do not discard state on a partial read.
			return fmt.Errorf("list tabs in %s: %w", ws.ID, err)
		}
		for i, tab := range tabs {
			if tab.ID == "" {
				return errors.New("empty tab ID")
			}
			live[tab.ID] = true
			base := state.Labels[tab.ID]
			if base == "" {
				base = numbered.ReplaceAllString(tab.Label, "")
				base = Sanitize(base)
				if base == "" {
					base = tab.Label
				}
				state.Labels[tab.ID] = base
			}
			expected := Format(i+1, base)
			if expected != tab.Label {
				if err := api.RenameTab(tab.ID, expected); err != nil {
					errs = append(errs, fmt.Errorf("rename tab %s: %w", tab.ID, err))
				}
			}
		}
	}
	for id := range state.Labels {
		if !live[id] {
			delete(state.Labels, id)
		}
	}
	return errors.Join(errs...)
}

func Update(api API, state *State, caller, raw string) error {
	label := Sanitize(raw)
	if label == "" {
		return nil
	}
	if caller == "" {
		return errors.New("HERDR_PANE_ID is required")
	}
	pane, err := api.CallerPane(caller)
	if err != nil {
		return err
	}
	if err := api.RenamePane(pane.ID, Truncate(label)); err != nil {
		return err
	}
	ensureState(state)
	state.Labels[pane.TabID] = Truncate(label)
	return RefreshAll(api, state)
}

type ActionContext struct {
	PaneID      string `json:"focused_pane_id"`
	TabID       string `json:"tab_id"`
	WorkspaceID string `json:"workspace_id"`
	CWD         string `json:"focused_pane_cwd"`
}

func validateContext(api API, ctx ActionContext) (herdr.Pane, error) {
	if ctx.PaneID == "" || ctx.TabID == "" || ctx.WorkspaceID == "" {
		return herdr.Pane{}, errors.New("incomplete plugin action context")
	}
	pane, err := api.CallerPane(ctx.PaneID)
	if err != nil {
		return pane, err
	}
	if pane.ID != ctx.PaneID || pane.TabID != ctx.TabID || pane.WorkspaceID != ctx.WorkspaceID {
		return pane, errors.New("pane changed since action was invoked")
	}
	return pane, nil
}

func NewTab(api API, state *State, ctx ActionContext) error {
	pane, err := validateContext(api, ctx)
	if err != nil {
		return err
	}
	tabs, err := api.Tabs(pane.WorkspaceID)
	if err != nil {
		return err
	}
	index := -1
	for i, tab := range tabs {
		if tab.ID == pane.TabID {
			index = i + 1
			break
		}
	}
	if index < 0 {
		return errors.New("current tab not found")
	}
	cwd := ctx.CWD
	if cwd == "" {
		cwd = pane.ForegroundCWD
	}
	if cwd == "" {
		cwd = pane.CWD
	}
	label := Sanitize(filepath.Base(cwd))
	if cwd == "" || label == "." || label == "" {
		label = "shell"
	}
	label = Truncate(label)
	tab, newPane, err := api.CreateTab(pane.WorkspaceID, cwd, label)
	if err != nil {
		return err
	}
	// Never delete a newly created tab on partial failure: it can already contain
	// a running shell. Report its ID instead so it can be recovered.
	if err := api.RenamePane(newPane.ID, label); err != nil {
		return fmt.Errorf("created tab %s, pane rename failed: %w", tab.ID, err)
	}
	ensureState(state)
	state.Labels[tab.ID] = label
	if err := api.MoveTab(tab.ID, index); err != nil {
		return fmt.Errorf("created tab %s, move failed: %w", tab.ID, err)
	}
	if err := api.FocusTab(tab.ID); err != nil {
		return fmt.Errorf("created tab %s, focus failed: %w", tab.ID, err)
	}
	return RefreshAll(api, state)
}

func ClosePane(api API, state *State, ctx ActionContext) error {
	pane, err := validateContext(api, ctx)
	if err != nil {
		return err
	}
	tabs, err := api.Tabs(pane.WorkspaceID)
	if err != nil {
		return err
	}
	count := 0
	for _, tab := range tabs {
		count += tab.PaneCount
	}
	if err := api.ClosePane(pane.ID); err != nil {
		return err
	}
	if count <= 1 {
		// The workspace itself may have disappeared.
		return nil
	}
	return RefreshAll(api, state)
}
