package storage

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"syscall"

	"github.com/hzhq1255/kubenav/internal/environment/model"
)

// ReadCurrent 读取条目的当前文件，不校验目录摘要。接管和修复须单独校验内容。
func (tx *session) ReadCurrent(e model.Entry) ([]byte, error) {
	if tx.err != nil {
		return nil, tx.err
	}
	path := tx.store.Path(e.ID)
	if path == "" || !model.ValidID(e.ID) {
		return nil, errors.New("invalid entry ID")
	}
	if tx.db == nil {
		return nil, errors.New("library does not exist")
	}
	return readPrivateConfig(path)
}

func (tx *session) Read(e model.Entry) ([]byte, error) {
	if tx.err != nil {
		return nil, tx.err
	}
	path := tx.store.Path(e.ID)
	if path == "" || !model.ValidDigest(e.Digest) {
		return nil, errors.New("invalid entry ID or digest")
	}
	if tx.db == nil {
		return nil, errors.New("library does not exist")
	}
	return readConfig(path, e.Digest)
}

func readConfig(path, digest string) ([]byte, error) {
	data, err := readPrivateConfig(path)
	if err != nil {
		return nil, err
	}
	if Digest(data) != digest {
		return nil, errors.New("managed config digest mismatch")
	}
	return data, nil
}

func readPrivateConfig(path string) ([]byte, error) {
	file, err := os.OpenFile(path, syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	if err := checkOpenPrivateFile(file); err != nil {
		return nil, err
	}
	data, err := io.ReadAll(io.LimitReader(file, maxConfigBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxConfigBytes {
		return nil, errors.New("managed config exceeds 16 MiB")
	}
	return data, nil
}

func privateFile(path string) error {
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if info.Mode() != 0600 {
		return errors.New("library file must be regular and mode 0600")
	}
	return nil
}

func checkOpenPrivateFile(file *os.File) error {
	info, err := file.Stat()
	if err != nil {
		return err
	}
	if info.Mode() != 0600 {
		return errors.New("library file must be regular and mode 0600")
	}
	return nil
}

func privateDir(path string) error {
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if info.Mode() != os.ModeDir|0700 {
		return errors.New("library directory must be a real directory and mode 0700")
	}
	return nil
}

func makePrivateDir(path string) error {
	if err := os.Mkdir(path, 0700); err != nil && !errors.Is(err, os.ErrExist) {
		return err
	}
	return privateDir(path)
}

func makeParents(path string) error {
	if _, err := os.Stat(path); err == nil {
		return nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := makeParents(filepath.Dir(path)); err != nil {
		return err
	}
	if err := makePrivateDir(path); err != nil {
		return err
	}
	return syncDir(filepath.Dir(path))
}

func createPrivateFile(path string, contents []byte) error {
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	if err = file.Chmod(0600); err == nil {
		if _, err = file.Write(contents); err == nil {
			err = file.Sync()
		}
	}
	if err := errors.Join(err, file.Close()); err != nil {
		_ = os.Remove(path)
		return err
	}
	return nil
}

func syncPath(path string) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	return errors.Join(file.Sync(), file.Close())
}

func syncDir(path string) error {
	return syncPath(path)
}

func removeFile(path string) error {
	if err := os.Remove(path); !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}
