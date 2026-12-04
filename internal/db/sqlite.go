package db

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"

	_ "modernc.org/sqlite"
)

const schemaSQL = `
CREATE TABLE IF NOT EXISTS albums (
	id TEXT PRIMARY KEY,
	title TEXT NOT NULL DEFAULT '',
	delete_token_hash TEXT NOT NULL,
	created_at INTEGER NOT NULL,
	expires_at INTEGER NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_albums_expires_at ON albums(expires_at);

CREATE TABLE IF NOT EXISTS images (
	id TEXT PRIMARY KEY,
	ext TEXT NOT NULL,
	mime_type TEXT NOT NULL,
	size_bytes INTEGER NOT NULL,
	width INTEGER NOT NULL,
	height INTEGER NOT NULL,
	storage_key TEXT NOT NULL,
	thumb_key TEXT NOT NULL DEFAULT '',
	album_id TEXT NOT NULL DEFAULT '',
	sort_order INTEGER NOT NULL DEFAULT 0,
	delete_token_hash TEXT NOT NULL,
	created_at INTEGER NOT NULL,
	expires_at INTEGER NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_images_expires_at ON images(expires_at);
`

// Open initializes a SQLite database at dbPath and runs schema migrations.
func Open(dbPath string) (*sql.DB, error) {
	if dbPath != ":memory:" {
		if err := os.MkdirAll(filepath.Dir(dbPath), 0o755); err != nil {
			return nil, fmt.Errorf("create db directory: %w", err)
		}
	}

	conn, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}

	// Single writer connection prevents SQLITE_BUSY under concurrent uploads.
	conn.SetMaxOpenConns(1)

	pragmas := []string{
		"PRAGMA journal_mode=WAL;",
		"PRAGMA busy_timeout=5000;",
		"PRAGMA synchronous=NORMAL;",
		"PRAGMA foreign_keys=ON;",
	}
	for _, p := range pragmas {
		if _, err := conn.Exec(p); err != nil {
			_ = conn.Close()
			return nil, fmt.Errorf("apply pragma %q: %w", p, err)
		}
	}

	if _, err := conn.Exec(schemaSQL); err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("migrate schema: %w", err)
	}

	if err := migrateImagesColumns(conn); err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("migrate images columns: %w", err)
	}

	if _, err := conn.Exec(`CREATE INDEX IF NOT EXISTS idx_images_album_id ON images(album_id, sort_order);`); err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("create album_id index: %w", err)
	}

	return conn, nil
}

func migrateImagesColumns(conn *sql.DB) error {
	rows, err := conn.Query(`PRAGMA table_info(images);`)
	if err != nil {
		return err
	}
	existing := make(map[string]bool)
	for rows.Next() {
		var cid int
		var name, colType string
		var notNull int
		var dflt sql.NullString
		var pk int
		if err := rows.Scan(&cid, &name, &colType, &notNull, &dflt, &pk); err != nil {
			_ = rows.Close()
			return err
		}
		existing[name] = true
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return err
	}
	_ = rows.Close()

	additions := []struct {
		name string
		stmt string
	}{
		{"thumb_key", `ALTER TABLE images ADD COLUMN thumb_key TEXT NOT NULL DEFAULT '';`},
		{"album_id", `ALTER TABLE images ADD COLUMN album_id TEXT NOT NULL DEFAULT '';`},
		{"sort_order", `ALTER TABLE images ADD COLUMN sort_order INTEGER NOT NULL DEFAULT 0;`},
	}
	for _, col := range additions {
		if existing[col.name] {
			continue
		}
		if _, err := conn.Exec(col.stmt); err != nil {
			return fmt.Errorf("add column %s: %w", col.name, err)
		}
	}
	return nil
}
