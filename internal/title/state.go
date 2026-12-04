package title

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"time"
)

// Store serializes all operations for one socket, including Herdr writes.
// Its files can contain commands and must not be readable by other users.
type Store struct{ Dir string }

func StoreForSocket(socket string) (Store, error) {
	if socket == "" {
		return Store{}, errors.New("HERDR_SOCKET_PATH is required")
	}
	base, err := os.UserCacheDir()
	if err != nil {
		return Store{}, err
	}
	hash := sha256.Sum256([]byte(socket))
	return Store{Dir: filepath.Join(base, "herdr-auto-title", hex.EncodeToString(hash[:16]))}, nil
}

func (s Store) WithState(fn func(*State) error) error {
	if err := os.MkdirAll(s.Dir, 0o700); err != nil {
		return err
	}
	lock, err := os.OpenFile(filepath.Join(s.Dir, "lock"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return err
	}
	defer lock.Close()
	deadline := time.Now().Add(3 * time.Second)
	for {
		err = syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
		if err == nil {
			break
		}
		if !errors.Is(err, syscall.EWOULDBLOCK) && !errors.Is(err, syscall.EAGAIN) {
			return err
		}
		if time.Now().After(deadline) {
			return errors.New("title lock timed out")
		}
		time.Sleep(10 * time.Millisecond)
	}
	defer syscall.Flock(int(lock.Fd()), syscall.LOCK_UN)
	path := filepath.Join(s.Dir, "state.json")
	var state State
	data, err := os.ReadFile(path)
	if err == nil {
		if err := json.Unmarshal(data, &state); err != nil {
			return fmt.Errorf("invalid title state: %w", err)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	opErr := fn(&state)
	encoded, err := json.Marshal(state)
	if err != nil {
		return errors.Join(opErr, err)
	}
	tmp, err := os.CreateTemp(s.Dir, ".state-*")
	if err != nil {
		return errors.Join(opErr, err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err = tmp.Write(encoded); err == nil {
		err = tmp.Close()
	} else {
		tmp.Close()
	}
	if err == nil {
		err = os.Rename(tmpName, path)
	}
	return errors.Join(opErr, err)
}
