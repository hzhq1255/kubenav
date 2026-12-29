package storage

import (
	"path/filepath"
	"testing"

	"github.com/hzhq1255/kubenav/internal/kube"
)

// 固定 100 条库；除打开连接外，各项复用已打开的会话。
func BenchmarkLibrary(b *testing.B) {
	store := storeFor(b, filepath.Join(b.TempDir(), "library"))
	changes := make([]Change, 100)
	for i := range changes {
		changes[i] = changeFor(b, `apiVersion: v1
kind: Config
current-context: context
contexts:
- name: context
  context: {cluster: local, namespace: demo}
clusters:
- name: local
  cluster: {server: https://127.0.0.1:1}
`)
	}
	mustApply(b, store, changes...)
	entry := changes[0].Entry
	if err := store.withSession(func(tx *session) error {
		measure := func(name string, op func() error) {
			b.Run(name, func(b *testing.B) {
				b.ReportAllocs()
				for b.Loop() {
					if err := op(); err != nil {
						b.Fatal(err)
					}
				}
			})
		}
		measure("openClose", func() error {
			db, err := openDB(filepath.Join(store.Root, dbName), "rw")
			if err != nil {
				return err
			}
			return db.Close()
		})
		measure("version", func() error {
			var version int
			return tx.db.QueryRow("PRAGMA user_version").Scan(&version)
		})
		measure("schema", func() error { return validateSchema(tx.db, schemaVersion) })
		measure("recover", func() error { _, err := tx.recover(""); return err })
		measure("list100", func() error { _, err := tx.List(); return err })
		measure("readDigest", func() error { _, err := tx.Read(entry); return err })
		measure("readYAML", func() error {
			data, err := tx.ReadCurrent(entry)
			if err != nil {
				return err
			}
			_, err = kube.InspectManaged(data, entry.Context)
			return err
		})
		return nil
	}); err != nil {
		b.Fatal(err)
	}
}
