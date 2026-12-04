package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"herdr-auto-title/internal/title"
	"herdr-auto-title/pkg/herdr"
)

// Opt in because this test starts a real, isolated Herdr server and takes
// over 30 seconds. It never connects to the user's Herdr socket.
func TestHerdrWatcherRestarts(t *testing.T) {
	if os.Getenv("HERDR_AUTO_TITLE_INTEGRATION") != "1" {
		t.Skip("set HERDR_AUTO_TITLE_INTEGRATION=1 to run isolated Herdr integration")
	}
	herdrBin, err := exec.LookPath("herdr")
	if err != nil {
		t.Fatal(err)
	}
	zshBin, err := exec.LookPath("zsh")
	if err != nil {
		t.Fatal(err)
	}
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	base, err := os.MkdirTemp("/tmp/opencode", "hat-")
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if t.Failed() {
			if log, err := os.ReadFile(filepath.Join(base, "server.log")); err == nil {
				t.Logf("isolated Herdr server log:\n%s", log)
			}
		}
		_ = os.RemoveAll(base)
	}()
	home := filepath.Join(base, "home")
	config := filepath.Join(base, "config")
	cache := filepath.Join(base, "cache")
	plugin := filepath.Join(base, "plugin")
	project := filepath.Join(base, "project")
	for _, dir := range []string{home, config, cache, filepath.Join(plugin, "bin"), filepath.Join(plugin, "scripts"), project} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	for _, file := range []string{"herdr-plugin.toml", "scripts/herdr-auto-title.zsh"} {
		data, err := os.ReadFile(filepath.Join(root, file))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(plugin, file), data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	build := exec.Command("go", "build", "-o", filepath.Join(plugin, "bin", "herdr-auto-title"), "./cmd/herdr-auto-title")
	build.Dir = root
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build: %v: %s", err, out)
	}
	conf := fmt.Sprintf("onboarding = false\n[update]\nversion_check = false\n[terminal]\ndefault_shell = %q\nshell_mode = \"non_login\"\n", zshBin)
	configFile := filepath.Join(config, "config.toml")
	if err := os.WriteFile(configFile, []byte(conf), 0o600); err != nil {
		t.Fatal(err)
	}
	zshrc := fmt.Sprintf("source %q\nPS1='test> '\n", filepath.Join(plugin, "scripts", "herdr-auto-title.zsh"))
	if err := os.WriteFile(filepath.Join(home, ".zshrc"), []byte(zshrc), 0o600); err != nil {
		t.Fatal(err)
	}
	env := isolatedEnv(home, config, cache, configFile, zshBin)
	cli := func(args ...string) ([]byte, error) {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, herdrBin, append([]string{"--session", "test"}, args...)...)
		cmd.Env = env
		return cmd.CombinedOutput()
	}
	mustCLI := func(args ...string) []byte {
		t.Helper()
		out, err := cli(args...)
		if err != nil {
			t.Fatalf("herdr %v: %v: %s", args, err, out)
		}
		return out
	}
	mustCLI("plugin", "link", plugin)
	socket := filepath.Join(config, "herdr", "sessions", "test", "herdr.sock")
	client := herdr.Client{Socket: socket}
	var server *exec.Cmd
	startServer := func() {
		t.Helper()
		log, err := os.OpenFile(filepath.Join(base, "server.log"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
		if err != nil {
			t.Fatal(err)
		}
		server = exec.Command(herdrBin, "--session", "test", "server")
		server.Env, server.Stdout, server.Stderr = env, log, log
		if err := server.Start(); err != nil {
			log.Close()
			t.Fatal(err)
		}
		log.Close()
		waitFor(t, 10*time.Second, "test server socket", func() bool {
			_, err := client.Workspaces()
			return err == nil
		})
		waitFor(t, 10*time.Second, "plugin startup hook", func() bool {
			out, err := cli("plugin", "log", "list", "--plugin", "herdr-auto-title")
			if err != nil {
				return false
			}
			var result struct {
				Result struct {
					Logs []struct {
						Event  string `json:"event"`
						Status string `json:"status"`
					} `json:"logs"`
				} `json:"result"`
			}
			if json.Unmarshal(out, &result) != nil {
				return false
			}
			for _, log := range result.Result.Logs {
				if log.Event == "startup" && log.Status == "succeeded" {
					return true
				}
			}
			return false
		})
	}
	stopServer := func() {
		t.Helper()
		if server == nil {
			return
		}
		mustCLI("server", "stop")
		if err := server.Wait(); err != nil {
			t.Fatalf("test server stop: %v", err)
		}
		server = nil
	}
	defer func() {
		if server != nil && server.Process != nil {
			// Only the explicitly started server in the isolated test HOME.
			// Prefer a graceful stop so its shell and watcher also exit.
			if _, err := cli("server", "stop"); err != nil {
				_ = server.Process.Kill()
			}
			_ = server.Wait()
		}
	}()

	startServer()
	var created struct {
		Result struct {
			Workspace struct {
				ID string `json:"workspace_id"`
			} `json:"workspace"`
			Tab struct {
				ID string `json:"tab_id"`
			} `json:"tab"`
			Pane struct {
				ID string `json:"pane_id"`
			} `json:"root_pane"`
		} `json:"result"`
	}
	if err := json.Unmarshal(mustCLI("workspace", "create", "--cwd", project, "--label", "test", "--focus"), &created); err != nil {
		t.Fatal(err)
	}
	workspace, tab, pane := created.Result.Workspace.ID, created.Result.Tab.ID, created.Result.Pane.ID
	if workspace == "" || tab == "" || pane == "" {
		t.Fatalf("incomplete workspace creation: %+v", created)
	}
	store, err := titleStoreForTest(socket, cache)
	if err != nil {
		t.Fatal(err)
	}
	waitFor(t, 10*time.Second, "initial shell title", func() bool { return tabLabel(client, workspace, tab) == "1: project" })
	shellPID := waitForShellPID(t, cli, pane)
	firstMarker := waitForMarker(t, store.Dir, shellPID, "")
	checkRestoration(t, client, workspace, tab, "initial shell")

	mustCLI("pane", "run", pane, "exec zsh")
	secondMarker := waitForMarker(t, store.Dir, shellPID, firstMarker)
	if firstMarker == secondMarker {
		t.Fatal("exec zsh did not replace the watcher")
	}
	waitFor(t, 10*time.Second, "title after exec zsh", func() bool { return tabLabel(client, workspace, tab) == "1: project" })
	checkRestoration(t, client, workspace, tab, "after Zsh restart")
	waitForWatcherCount(t, filepath.Join(plugin, "bin", "herdr-auto-title"), 1)

	stopServer()
	startServer()
	waitFor(t, 10*time.Second, "restored workspace", func() bool {
		workspaces, err := client.Workspaces()
		return err == nil && len(workspaces) == 1
	})
	tabs, err := client.Tabs(workspace)
	if err != nil || len(tabs) != 1 {
		t.Fatalf("restored tabs: %+v, %v", tabs, err)
	}
	tab = tabs[0].ID
	var restoredPanes struct {
		Result struct {
			Panes []struct {
				ID string `json:"pane_id"`
			} `json:"panes"`
		} `json:"result"`
	}
	if err := json.Unmarshal(mustCLI("pane", "list", "--workspace", workspace), &restoredPanes); err != nil || len(restoredPanes.Result.Panes) != 1 {
		t.Fatalf("restored panes: %+v, %v", restoredPanes, err)
	}
	pane = restoredPanes.Result.Panes[0].ID
	waitFor(t, 15*time.Second, "restored shell title", func() bool { return tabLabel(client, workspace, tab) == "1: project" })
	shellPID = waitForShellPID(t, cli, pane)
	thirdMarker := waitForMarker(t, store.Dir, shellPID, secondMarker)
	if thirdMarker == secondMarker {
		t.Fatal("Herdr restart did not start a new watcher")
	}
	checkRestoration(t, client, workspace, tab, "after Herdr restart")
	waitForWatcherCount(t, filepath.Join(plugin, "bin", "herdr-auto-title"), 1)
	stopServer()
	waitForWatcherCount(t, filepath.Join(plugin, "bin", "herdr-auto-title"), 0)
}

func isolatedEnv(home, config, cache, configFile, shell string) []string {
	var env []string
	for _, item := range os.Environ() {
		key, _, _ := strings.Cut(item, "=")
		if strings.HasPrefix(key, "HERDR_") || strings.HasPrefix(key, "XDG_") || key == "HOME" || key == "SHELL" || key == "ZDOTDIR" {
			continue
		}
		env = append(env, item)
	}
	return append(env, "HOME="+home, "XDG_CONFIG_HOME="+config, "XDG_CACHE_HOME="+cache,
		"HERDR_CONFIG_PATH="+configFile, "SHELL="+shell)
}

func titleStoreForTest(socket, cache string) (title.Store, error) {
	// StoreForSocket uses the cache setting; this test must not modify the
	// process environment because other tests can run concurrently.
	cmd := exec.Command(os.Args[0], "-test.run=^TestStorePathHelper$")
	cmd.Env = append(os.Environ(), "HERDR_TEST_STORE_HELPER=1", "XDG_CACHE_HOME="+cache, "HERDR_SOCKET_PATH="+socket)
	out, err := cmd.Output()
	return title.Store{Dir: strings.TrimSpace(string(out))}, err
}

func TestStorePathHelper(t *testing.T) {
	if os.Getenv("HERDR_TEST_STORE_HELPER") != "1" {
		return
	}
	store, err := title.StoreForSocket(os.Getenv("HERDR_SOCKET_PATH"))
	if err != nil {
		os.Exit(1)
	}
	fmt.Print(store.Dir)
	os.Exit(0)
}

func waitFor(t *testing.T, timeout time.Duration, description string, condition func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if condition() {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", description)
}

func waitForShellPID(t *testing.T, cli func(...string) ([]byte, error), pane string) int {
	t.Helper()
	var pid int
	waitFor(t, 15*time.Second, "restored shell process", func() bool {
		out, err := cli("pane", "process-info", "--pane", pane)
		if err != nil {
			return false
		}
		var result struct {
			Result struct {
				ProcessInfo struct {
					ShellPID int `json:"shell_pid"`
				} `json:"process_info"`
			} `json:"result"`
		}
		if json.Unmarshal(out, &result) != nil || result.Result.ProcessInfo.ShellPID < 2 {
			return false
		}
		pid = result.Result.ProcessInfo.ShellPID
		return true
	})
	return pid
}

func waitForMarker(t *testing.T, dir string, pid int, previous string) string {
	t.Helper()
	var result string
	waitFor(t, 15*time.Second, "new watcher marker", func() bool {
		data, err := os.ReadFile(filepath.Join(dir, fmt.Sprintf("watch-%d", pid)))
		if err == nil && len(data) == 32 && string(data) != previous {
			result = string(data)
			return true
		}
		return false
	})
	return result
}

func tabLabel(client herdr.Client, workspace, tab string) string {
	tabs, err := client.Tabs(workspace)
	if err != nil {
		return ""
	}
	for _, item := range tabs {
		if item.ID == tab {
			return item.Label
		}
	}
	return ""
}

func checkRestoration(t *testing.T, client herdr.Client, workspace, tab, stage string) {
	t.Helper()
	for attempt := 0; attempt < 2; attempt++ {
		if err := client.RenameTab(tab, "manually changed"); err != nil {
			t.Fatal(err)
		}
		if got := tabLabel(client, workspace, tab); got != "manually changed" {
			t.Fatalf("%s: manual rename failed: %q", stage, got)
		}
		start := time.Now()
		waitFor(t, 13*time.Second, stage+" watcher restoration", func() bool {
			return tabLabel(client, workspace, tab) == "1: project"
		})
		elapsed := time.Since(start)
		// A rename can land just before a real tick; retry immediately after
		// it to observe a complete interval instead of failing spuriously.
		if elapsed >= 500*time.Millisecond {
			t.Logf("%s: label restored by watcher after %s", stage, elapsed.Round(time.Millisecond))
			return
		}
	}
	t.Fatalf("%s: repeated immediate restoration did not demonstrate the watcher timer", stage)
}

func waitForWatcherCount(t *testing.T, binary string, want int) {
	t.Helper()
	var pids []int
	waitFor(t, 12*time.Second, fmt.Sprintf("%d test watchers", want), func() bool {
		pids = nil
		entries, err := os.ReadDir("/proc")
		if err != nil {
			t.Fatalf("read /proc: %v", err)
		}
		for _, entry := range entries {
			pid, err := strconv.Atoi(entry.Name())
			if err != nil {
				continue
			}
			raw, err := os.ReadFile(filepath.Join("/proc", entry.Name(), "cmdline"))
			if err != nil {
				continue
			}
			args := strings.Split(string(raw), "\x00")
			if len(args) >= 2 && args[0] == binary && args[1] == "watch" {
				pids = append(pids, pid)
			}
		}
		return len(pids) == want
	})
	t.Logf("test watcher processes after lifecycle transition: %v", pids)
}
