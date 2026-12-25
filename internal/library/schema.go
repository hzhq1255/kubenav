package library

import (
	"database/sql"
	"errors"
	"fmt"
	"time"
)

const (
	schemaVersion = 3
	sessionsDDL   = `CREATE TABLE sessions (
		id TEXT PRIMARY KEY NOT NULL,
		scope TEXT NOT NULL CHECK(scope IN ('session', 'run')),
		entry_id TEXT NOT NULL,
		path TEXT NOT NULL,
		dir_key TEXT NOT NULL,
		file_key TEXT NOT NULL,
		next_key TEXT NOT NULL DEFAULT '',
		digest TEXT NOT NULL,
		next_entry TEXT NOT NULL DEFAULT '',
		next_digest TEXT NOT NULL DEFAULT '',
		owner INTEGER NOT NULL,
		owner_start TEXT NOT NULL,
		waiter_start TEXT NOT NULL,
		waiter INTEGER NOT NULL
	) STRICT`
	applicationID   = 0x4b535743
	probeTimeFormat = time.RFC3339Nano
	entryColumns    = "id, digest, context, name, group_name, description, tags, source_kind, source_locator, source_path, probe_time, probe_status, probe_version"
	entriesPrefix   = `CREATE TABLE entries (
		id TEXT PRIMARY KEY NOT NULL,
		digest TEXT NOT NULL,
		context TEXT NOT NULL,
		name TEXT NOT NULL,
		group_name TEXT NOT NULL,
		description TEXT NOT NULL,
		tags TEXT NOT NULL,
		source_kind TEXT NOT NULL,
		source_locator TEXT NOT NULL,
		source_path TEXT NOT NULL,
		probe_time TEXT NOT NULL,
		probe_status TEXT NOT NULL,
		probe_version TEXT NOT NULL`
	legacyEntriesDDL = entriesPrefix + `
	) STRICT`
	entriesDDL = entriesPrefix + `,
		probe_success INTEGER CHECK(probe_success IN (0, 1))
	) STRICT`
	stateDDL = `CREATE TABLE storage_state (
		singleton INTEGER PRIMARY KEY CHECK (singleton = 1),
		token TEXT NOT NULL
	) STRICT`
)

// 快照和活动库可能使用相同的 user_version，必须独立指定会话表和探测列。
type dbLayout struct {
	version         int
	sessions, probe bool
}

func activeLayout(version int) dbLayout {
	return dbLayout{version: version, sessions: version >= 2, probe: version >= 3}
}

func (format SnapshotFormat) layout() (dbLayout, error) {
	switch format {
	case SnapshotLegacy:
		return dbLayout{version: 1}, nil
	case SnapshotProbe:
		return dbLayout{version: 2, probe: true}, nil
	default:
		return dbLayout{}, errors.New("unsupported snapshot format")
	}
}

func (layout dbLayout) entriesDDL() string {
	if layout.probe {
		return entriesDDL
	}
	return legacyEntriesDDL
}

func (layout dbLayout) columns() string {
	if layout.probe {
		return entryColumns + ", probe_success"
	}
	return entryColumns + ", NULL"
}

func initSchema(db *sql.DB, layout dbLayout) error {
	sqlTx, err := db.Begin()
	if err != nil {
		return err
	}
	defer sqlTx.Rollback()
	for _, stmt := range []string{
		layout.entriesDDL(),
		stateDDL,
		"INSERT INTO storage_state VALUES (1, '')",
		fmt.Sprintf("PRAGMA application_id = %d", applicationID),
		fmt.Sprintf("PRAGMA user_version = %d", layout.version),
	} {
		if _, err := sqlTx.Exec(stmt); err != nil {
			return err
		}
	}
	if layout.sessions {
		if _, err := sqlTx.Exec(sessionsDDL); err != nil {
			return err
		}
	}
	return sqlTx.Commit()
}

func checkSchema(db schemaReader) error {
	return validateSchema(db, schemaVersion)
}

func validateSchema(db schemaReader, want int) error {
	return validateLayout(db, activeLayout(want))
}

type schemaReader interface {
	rowQueryer
	QueryRow(string, ...any) *sql.Row
}

func validateLayout(db schemaReader, want dbLayout) error {
	var app, version int
	if err := db.QueryRow("PRAGMA application_id").Scan(&app); err != nil {
		return err
	}
	if err := db.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		return err
	}
	if app != applicationID || version != want.version || version < 1 || version > schemaVersion {
		return errors.New("unsupported library database format or version")
	}
	type object struct {
		kind, table string
		ddl         sql.NullString
	}
	expected := map[string]object{
		"entries":                    {"table", "entries", sql.NullString{String: want.entriesDDL(), Valid: true}},
		"storage_state":              {"table", "storage_state", sql.NullString{String: stateDDL, Valid: true}},
		"sqlite_autoindex_entries_1": {"index", "entries", sql.NullString{}},
	}
	if want.sessions {
		expected["sessions"] = object{"table", "sessions", sql.NullString{String: sessionsDDL, Valid: true}}
		expected["sqlite_autoindex_sessions_1"] = object{"index", "sessions", sql.NullString{}}
	}
	rows, err := db.Query("SELECT type, name, tbl_name, sql FROM sqlite_schema")
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var kind, name, table string
		var ddl sql.NullString
		if err := rows.Scan(&kind, &name, &table, &ddl); err != nil {
			return errors.New("invalid library schema")
		}
		if want, ok := expected[name]; !ok || kind != want.kind || table != want.table || ddl != want.ddl {
			return errors.New("invalid library schema")
		}
		delete(expected, name)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if len(expected) != 0 {
		return errors.New("incomplete library schema")
	}
	return nil
}
