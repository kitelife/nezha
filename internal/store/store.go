// Package store keeps the list of uploaded files in the SQLite database
// earlier versions created, so existing history keeps working.
package store

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"

	_ "modernc.org/sqlite"
)

// Record is a row of the files table.
type Record struct {
	ID         int64
	Name       string
	Size       int64
	URL        string
	UploadTime string
}

// Store is the files database.
type Store struct {
	db *sql.DB
}

// Open opens the database at path, creating its directory and table when
// needed.
func Open(path string) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, fmt.Errorf("创建数据库目录失败: %w", err)
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, fmt.Errorf("打开数据库失败: %w", err)
	}
	// SQLite allows one writer; a small pool avoids lock contention while
	// uploads and deletes may run at the same time.
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS files (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		name TEXT NOT NULL,
		size INTEGER NOT NULL,
		url TEXT NOT NULL,
		upload_time TEXT NOT NULL
	);`); err != nil {
		db.Close()
		return nil, fmt.Errorf("创建数据表失败: %w", err)
	}
	return &Store{db: db}, nil
}

// Close closes the database.
func (s *Store) Close() error {
	return s.db.Close()
}

// Insert records an uploaded file and returns its id.
func (s *Store) Insert(name string, size int64, url, uploadTime string) (int64, error) {
	result, err := s.db.Exec(
		"INSERT INTO files (name, size, url, upload_time) VALUES (?, ?, ?, ?)",
		name, size, url, uploadTime,
	)
	if err != nil {
		return 0, fmt.Errorf("写入数据库失败: %w", err)
	}
	id, err := result.LastInsertId()
	if err != nil {
		return 0, fmt.Errorf("读取记录 ID 失败: %w", err)
	}
	return id, nil
}

// List returns every file, newest first.
func (s *Store) List() ([]Record, error) {
	rows, err := s.db.Query("SELECT id, name, size, url, upload_time FROM files ORDER BY id DESC")
	if err != nil {
		return nil, fmt.Errorf("查询失败: %w", err)
	}
	defer rows.Close()

	records := []Record{}
	for rows.Next() {
		var record Record
		if err := rows.Scan(&record.ID, &record.Name, &record.Size, &record.URL, &record.UploadTime); err != nil {
			return nil, fmt.Errorf("读取记录失败: %w", err)
		}
		records = append(records, record)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("查询失败: %w", err)
	}
	return records, nil
}

// URL returns the stored URL of the file with the given id.
func (s *Store) URL(id int64) (string, error) {
	var url string
	if err := s.db.QueryRow("SELECT url FROM files WHERE id = ?", id).Scan(&url); err != nil {
		if err == sql.ErrNoRows {
			return "", fmt.Errorf("未找到该文件记录")
		}
		return "", fmt.Errorf("查询失败: %w", err)
	}
	return url, nil
}

// Delete removes the file with the given id.
func (s *Store) Delete(id int64) error {
	if _, err := s.db.Exec("DELETE FROM files WHERE id = ?", id); err != nil {
		return fmt.Errorf("删除数据库记录失败: %w", err)
	}
	return nil
}
