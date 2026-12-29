package storage

import (
	"github.com/hzhq1255/kubenav/internal/environment/model"
)

// Transaction 只在库锁回调内有效，不向用例暴露数据库或事务日志。
type Transaction interface {
	List() ([]model.Entry, error)
	Read(model.Entry) ([]byte, error)
	ReadCurrent(model.Entry) ([]byte, error)
	Apply([]Change) error
	CopyReferences(string) (int, error)
}

// SnapshotFormat 描述不含会话的逻辑快照，独立于活动库版本。
type SnapshotFormat uint8

const (
	SnapshotLegacy SnapshotFormat = 1
	SnapshotProbe  SnapshotFormat = 2
)

// SnapshotReader 在同一个库会话内读取归档需要的数据。
type SnapshotReader interface {
	SnapshotInventory() ([]SnapshotEntry, error)
	Snapshot(path string, format SnapshotFormat) error
	Read(model.Entry) ([]byte, error)
}

type RestoreStage interface {
	Close()
	SnapshotPath() string
	ConfigPath(id string) string
	ReadEntries(format SnapshotFormat) ([]model.Entry, error)
	Seal([]model.Entry) error
	Install() error
}

func (s Store) InTransaction(run func(Transaction) error) error {
	return s.withSession(func(tx *session) error { return run(tx) })
}

func (s Store) WithSnapshot(run func(SnapshotReader) error) error {
	return s.withSession(func(tx *session) error { return run(tx) })
}
