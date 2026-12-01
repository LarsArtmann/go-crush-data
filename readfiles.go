package crushdata

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
)

// ReadFiles returns the paths the agent actually opened during a session,
// most recently read first — the same ordering upstream's read_files listing
// uses (ORDER BY read_at DESC). Databases that predate the table return an
// empty slice.
func (db *DB) ReadFiles(ctx context.Context, sessionID string) ([]string, error) {
	if !db.schema.ReadFilesTable {
		return []string{}, nil
	}

	rows, err := db.handle.QueryContext(
		ctx,
		"SELECT path FROM read_files WHERE session_id = ? ORDER BY read_at DESC",
		sessionID,
	)
	if err != nil {
		return nil, fmt.Errorf("read files of session %s from %s: %w", sessionID, db.path, err)
	}

	values, err := collectRows(rows, "read_files", func(rows *sql.Rows) (string, error) {
		var path string
		if err := rows.Scan(&path); err != nil {
			return "", fmt.Errorf("scan read_files row: %w", err)
		}

		return path, nil
	})
	if err != nil {
		return nil, err
	}

	return slices.DeleteFunc(values, func(path string) bool { return path == "" }), nil
}
