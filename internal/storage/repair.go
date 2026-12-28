package storage

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/hzhq1255/kubenav/internal/environment/model"
)

// RepairTarget 记录预览时的目录和磁盘状态。救援副本路径仅供展示。
type RepairTarget struct {
	Entry      model.Entry
	DiskDigest string
	BackupPath string
	nonce      string
}

func (s Store) rescuePath(id, nonce string) string {
	return filepath.Join(s.Root, "backups", "repair-"+id+"-"+nonce+configSuffix)
}

func (s Store) withRepair(fn func(*Session) error) error {
	return s.withLock(func(s Store) error {
		return s.lockedSession(openRepair, func(tx *Session) error {
			if tx.db == nil {
				return errors.New("library does not exist")
			}
			return fn(tx)
		})
	})
}

// PrepareRepair 只读原件，不接管摘要、不创建救援副本。原始字节仅供用例校验。
func (s Store) PrepareRepair(id string) (RepairTarget, []byte, error) {
	var target RepairTarget
	var data []byte
	if !model.ValidID(id) {
		return target, nil, errors.New("invalid entry ID")
	}
	err := s.withRepair(func(tx *Session) error {
		e, err := scanEntry(tx.db.QueryRow("SELECT "+activeLayout(tx.version).columns()+" FROM entries WHERE id = ?", id))
		if err != nil {
			return err
		}
		data, err = tx.ReadCurrent(e)
		if err != nil {
			return err
		}
		nonce, err := NewID()
		if err != nil {
			return err
		}
		target = RepairTarget{Entry: e, DiskDigest: Digest(data), BackupPath: tx.store.rescuePath(id, nonce), nonce: nonce}
		return nil
	})
	if err != nil {
		return RepairTarget{}, nil, err
	}
	return target, data, nil
}

// Repair 仅提交用例已按原 context 校验并经用户确认的单条候选。
func (s Store) Repair(target RepairTarget, candidate []byte) error {
	if len(candidate) == 0 || len(candidate) > maxConfigBytes {
		return errors.New("invalid repair candidate")
	}
	digest := Digest(candidate)
	if digest == target.DiskDigest {
		return errors.New("repair candidate matches original config")
	}
	return s.withRepair(func(tx *Session) error {
		e := target.Entry
		if !model.ValidID(target.nonce) || !model.ValidID(e.ID) || target.BackupPath != tx.store.rescuePath(e.ID, target.nonce) {
			return errors.New("invalid repair target")
		}
		e.ReplaceConfig(digest)
		return tx.apply([]Change{{Entry: e, Data: candidate}}, &target)
	})
}

func (tx *Session) stageRepair(sqlTx *sql.Tx, m *manifest, target RepairTarget, change Change) error {
	want := target.Entry
	e, err := scanEntry(sqlTx.QueryRow("SELECT "+activeLayout(tx.version).columns()+" FROM entries WHERE id = ?", want.ID))
	if err != nil {
		return err
	}
	if e.Digest != want.Digest || e.Context != want.Context || e.Source != want.Source || !e.SameMetadata(want) || e.Probe != want.Probe {
		return errors.New("repair entry changed since preview")
	}
	data, err := readConfig(tx.store.Path(e.ID), target.DiskDigest)
	if err != nil {
		return err
	}
	if err := tx.store.saveRescue(target, data); err != nil {
		return fmt.Errorf("cannot preserve original config: %w", err)
	}
	// 救援副本独立于事务目录。暂存时再读原件，旧状态始终使用确认过的磁盘摘要。
	if err := tx.stageFile(m, change, target.DiskDigest); err != nil {
		return err
	}
	return writeEntry(sqlTx, change, activeLayout(tx.version))
}

func (s Store) saveRescue(target RepairTarget, data []byte) error {
	path := s.rescuePath(target.Entry.ID, target.nonce)
	tmp, err := s.stageRescue(path, data)
	if err != nil {
		return err
	}
	if _, err := readConfig(tmp, target.DiskDigest); err != nil {
		return errors.Join(err, removeFile(tmp))
	}
	// 只发布已核验的完整副本。同名冲突或发布后同步失败都不能删除正式路径。
	if err := os.Link(tmp, path); err != nil {
		return errors.Join(err, removeFile(tmp))
	}
	return errors.Join(removeFile(tmp), syncDir(filepath.Dir(path)))
}

func (s Store) stageRescue(path string, data []byte) (string, error) {
	dir := filepath.Dir(path)
	if err := makePrivateDir(dir); err != nil {
		return "", err
	}
	if err := syncDir(s.Root); err != nil {
		return "", err
	}
	tmp := filepath.Join(dir, "."+filepath.Base(path)+".tmp")
	if err := createPrivateFile(tmp, data); err != nil {
		return "", err
	}
	return tmp, nil
}
