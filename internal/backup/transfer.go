package backup

import (
	"github.com/hzhq1255/kubenav/internal/common/localfs"
	"github.com/hzhq1255/kubenav/internal/environment"
	"github.com/hzhq1255/kubenav/internal/storage"
)

type Backup interface {
	Backup(path string) (string, error)
}

type Restore interface {
	Restore(path, root string, confirm func(RestorePreview) error) (string, error)
}

type Transfer interface {
	Backup
	Restore
}

type recoveryStore interface {
	SnapshotSource
	InTransaction(func(storage.Transaction) error) error
	CheckRestoreTarget() error
	NewRestoreStage() (storage.RestoreStage, error)
	RootPath() string
}

type useCase struct {
	home    string
	store   recoveryStore
	archive Archive
}

func NewTransfer(home string, store recoveryStore) Transfer {
	return useCase{home: home, store: store, archive: New()}
}

func (u useCase) Backup(path string) (string, error) {
	path, err := localfs.Absolute(u.home, path)
	if err != nil {
		return "", err
	}
	// 归档前先接管磁盘上的当前内容，避免一个外部修改让整库备份失败。
	if err := u.store.InTransaction(func(tx storage.Transaction) error {
		entries, err := tx.List()
		if err != nil {
			return err
		}
		for _, entry := range entries {
			if _, _, _, err := environment.Reconcile(tx, entry); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		return "", err
	}
	return path, u.archive.Create(u.store, path)
}

type RestorePreview struct {
	Target       string
	Count        int
	Names        []string
	Dependencies map[string]int
}

func (u useCase) Restore(path, root string, confirm func(RestorePreview) error) (string, error) {
	path, err := localfs.Absolute(u.home, path)
	if err != nil {
		return "", err
	}
	store := u.store
	if root != "" {
		target, err := localfs.Absolute(u.home, root)
		if err != nil {
			return "", err
		}
		destination, err := storage.New(target)
		if err != nil {
			return "", err
		}
		destination.MigrationBackup = MigrationBackup
		store = destination
	}
	stage, err := store.NewRestoreStage()
	if err != nil {
		return store.RootPath(), err
	}
	defer stage.Close()
	preview, err := u.archive.PrepareRestore(path, stage)
	if err != nil {
		return store.RootPath(), err
	}
	if err := store.CheckRestoreTarget(); err != nil {
		return store.RootPath(), err
	}
	// 确认期间不持库锁；发布时重新检查目标。
	if err := confirm(RestorePreview{Target: store.RootPath(), Count: preview.Count, Names: preview.Names, Dependencies: preview.Dependencies}); err != nil {
		return store.RootPath(), err
	}
	return store.RootPath(), stage.Install()
}
