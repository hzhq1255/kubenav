package library

import (
	"database/sql"
	"encoding/json"
	"errors"
	"time"
	"unicode/utf8"

	"github.com/hzhq1255/kubenav/internal/catalog"
)

func (tx *Session) List() ([]catalog.Entry, error) {
	if tx.err != nil {
		return nil, tx.err
	}
	if tx.db == nil {
		return nil, nil
	}
	return listEntries(tx.db, activeLayout(tx.version))
}

func listEntries(db *sql.DB, layout dbLayout) ([]catalog.Entry, error) {
	rows, err := db.Query("SELECT " + layout.columns() + " FROM entries ORDER BY id")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var entries []catalog.Entry
	for rows.Next() {
		entry, err := scanEntry(rows)
		if err != nil {
			return nil, err
		}
		entries = append(entries, entry)
	}
	return entries, rows.Err()
}

type rowScanner interface {
	Scan(...any) error
}

func scanEntry(row rowScanner) (catalog.Entry, error) {
	var e catalog.Entry
	var tags, probeTime string
	var outcome any
	if err := row.Scan(&e.ID, &e.Digest, &e.Context, &e.Name, &e.Group, &e.Description, &tags, &e.Source.Kind, &e.Source.Locator, &e.Source.Path, &probeTime, &e.Probe.Status, &e.Probe.Version, &outcome); err != nil {
		return catalog.Entry{}, err
	}
	switch outcome {
	case nil:
		e.Probe.Outcome = catalog.ProbeUnknown
	case int64(0):
		e.Probe.Outcome = catalog.ProbeFailed
	case int64(1):
		e.Probe.Outcome = catalog.ProbePassed
	default:
		return catalog.Entry{}, errors.New("invalid library probe outcome")
	}
	var values []*string
	if err := json.Unmarshal([]byte(tags), &values); err != nil || values == nil || !utf8.ValidString(tags) {
		return catalog.Entry{}, errors.New("invalid library tags")
	}
	for _, value := range values {
		if value == nil {
			return catalog.Entry{}, errors.New("invalid library tag")
		}
		e.Tags = append(e.Tags, *value)
	}
	if probeTime != "" {
		t, err := time.Parse(probeTimeFormat, probeTime)
		if err != nil || t.IsZero() || t.UTC().Format(probeTimeFormat) != probeTime {
			return catalog.Entry{}, errors.New("invalid library probe time")
		}
		e.Probe.Time = t
	}
	return e, e.Validate()
}

func writeEntry(tx *sql.Tx, change Change, layout dbLayout) error {
	e := change.Entry
	if change.Delete {
		_, err := tx.Exec("DELETE FROM entries WHERE id = ?", e.ID)
		return err
	}
	tags := []byte("[]")
	if len(e.Tags) != 0 {
		// Entry.Validate 已校验每个字符串。
		var err error
		tags, err = json.Marshal(e.Tags)
		if err != nil {
			return err
		}
	}
	probeTime := ""
	if !e.Probe.Time.IsZero() {
		probeTime = e.Probe.Time.UTC().Format(probeTimeFormat)
	}
	columns, placeholders := entryColumns, "?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?"
	args := []any{e.ID, e.Digest, e.Context, e.Name, e.Group, e.Description, string(tags), e.Source.Kind, e.Source.Locator, e.Source.Path, probeTime, e.Probe.Status, e.Probe.Version}
	update := ""
	if layout.probe {
		var value any
		switch e.Probe.Outcome {
		case catalog.ProbeUnknown:
		case catalog.ProbeFailed:
			value = 0
		case catalog.ProbePassed:
			value = 1
		default:
			return errors.New("invalid library probe outcome")
		}
		columns, placeholders = layout.columns(), placeholders+", ?"
		args = append(args, value)
		update = ", probe_success = excluded.probe_success"
	} else if e.Probe.Outcome != catalog.ProbeUnknown {
		return errors.New("legacy snapshot cannot preserve probe outcome")
	}
	_, err := tx.Exec(`INSERT INTO entries (`+columns+`) VALUES (`+placeholders+`)
		ON CONFLICT(id) DO UPDATE SET digest = excluded.digest, context = excluded.context,
		name = excluded.name, group_name = excluded.group_name, description = excluded.description, tags = excluded.tags,
		source_kind = excluded.source_kind, source_locator = excluded.source_locator, source_path = excluded.source_path,
		probe_time = excluded.probe_time, probe_status = excluded.probe_status, probe_version = excluded.probe_version`+update, args...)
	return err
}
