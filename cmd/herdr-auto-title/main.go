package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"syscall"
	"time"

	"herdr-auto-title/internal/title"
	"herdr-auto-title/pkg/herdr"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "auto-title:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 {
		return errors.New("usage: herdr-auto-title update|watch|refresh|new-tab|close-pane")
	}
	socket := os.Getenv("HERDR_SOCKET_PATH")
	client := herdr.Client{Socket: socket}
	store, err := title.StoreForSocket(socket)
	if err != nil {
		return err
	}
	switch args[0] {
	case "update":
		if len(args) != 1 {
			return errors.New("usage: update (label on stdin)")
		}
		input, err := io.ReadAll(io.LimitReader(os.Stdin, 64*1024))
		if err != nil {
			return err
		}
		return store.WithState(func(state *title.State) error {
			return title.Update(client, state, os.Getenv("HERDR_PANE_ID"), string(input))
		})
	case "refresh":
		if len(args) != 1 {
			return errors.New("usage: refresh")
		}
		return store.WithState(func(state *title.State) error {
			return title.RefreshAll(client, state)
		})
	case "new-tab", "close-pane":
		if len(args) != 1 {
			return errors.New("unexpected action arguments")
		}
		var context title.ActionContext
		if err := json.Unmarshal([]byte(os.Getenv("HERDR_PLUGIN_CONTEXT_JSON")), &context); err != nil {
			return errors.New("invalid plugin action context")
		}
		return store.WithState(func(state *title.State) error {
			if args[0] == "new-tab" {
				return title.NewTab(client, state, context)
			}
			return title.ClosePane(client, state, context)
		})
	case "watch":
		if len(args) != 2 {
			return errors.New("usage: watch SHELL_PID")
		}
		parent, err := strconv.Atoi(args[1])
		if err != nil || parent < 2 {
			return errors.New("invalid shell PID")
		}
		return watch(parent, store, client)
	default:
		return errors.New("unknown command")
	}
}

func watch(parent int, store title.Store, client herdr.Client) error {
	if err := os.MkdirAll(store.Dir, 0o700); err != nil {
		return err
	}
	var nonce [16]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		return err
	}
	token := hex.EncodeToString(nonce[:])
	marker := filepath.Join(store.Dir, fmt.Sprintf("watch-%d", parent))
	if err := os.WriteFile(marker, []byte(token), 0o600); err != nil {
		return err
	}
	defer func() {
		if data, err := os.ReadFile(marker); err == nil && string(data) == token {
			os.Remove(marker)
		}
	}()
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, syscall.SIGTERM, syscall.SIGHUP, syscall.SIGINT)
	defer signal.Stop(signals)
	ticker := time.NewTicker(10 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-signals:
			return nil
		case <-ticker.C:
			if err := syscall.Kill(parent, 0); err != nil {
				return nil
			}
			data, err := os.ReadFile(marker)
			if err != nil || string(data) != token {
				return nil
			}
			// Retrying at the next tick is preferable to killing the shell or
			// losing its expected title after a temporary Herdr failure.
			_ = store.WithState(func(state *title.State) error {
				return title.RefreshAll(client, state)
			})
		}
	}
}
