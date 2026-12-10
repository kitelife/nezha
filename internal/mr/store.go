package mr

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

// Store keeps the review tasks in SQLite.
type Store struct {
	db *sql.DB
}

// Open opens the task database at path, creating its directory and table when
// needed.
func Open(path string) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, fmt.Errorf("创建数据库目录失败: %w", err)
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, fmt.Errorf("打开数据库失败: %w", err)
	}
	// SQLite allows one writer; a small pool avoids lock contention while the
	// background task persists progress.
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS mr_tasks (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		repo_path TEXT NOT NULL,
		target_branch TEXT NOT NULL,
		base_branch TEXT NOT NULL,
		status TEXT NOT NULL,
		stage TEXT NOT NULL,
		percent INTEGER NOT NULL DEFAULT 0,
		message TEXT NOT NULL DEFAULT '',
		diff_stat TEXT NOT NULL DEFAULT '',
		report TEXT NOT NULL DEFAULT '',
		error TEXT NOT NULL DEFAULT '',
		worktree_path TEXT NOT NULL DEFAULT '',
		log_lines TEXT NOT NULL DEFAULT '',
		created_at TEXT NOT NULL,
		updated_at TEXT NOT NULL,
		finished_at TEXT NOT NULL DEFAULT '',
		duration_ms INTEGER NOT NULL DEFAULT 0
	);`); err != nil {
		db.Close()
		return nil, fmt.Errorf("创建数据表失败: %w", err)
	}
	if _, err := db.Exec(`CREATE INDEX IF NOT EXISTS mr_tasks_status ON mr_tasks (status);`); err != nil {
		db.Close()
		return nil, fmt.Errorf("创建索引失败: %w", err)
	}
	return &Store{db: db}, nil
}

// Close closes the database.
func (s *Store) Close() error {
	return s.db.Close()
}

// Create inserts a task and returns its id.
func (s *Store) Create(task Task) (int64, error) {
	result, err := s.db.Exec(`INSERT INTO mr_tasks
		(repo_path, target_branch, base_branch, status, stage, percent, message,
		 diff_stat, report, error, worktree_path, log_lines, created_at,
		 updated_at, finished_at, duration_ms)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		task.RepoPath, task.TargetBranch, task.BaseBranch, task.Status,
		task.Stage, task.Percent, task.Message, task.DiffStat, task.Report,
		task.Error, task.WorktreePath, strings.Join(task.LogLines, "\n"),
		task.CreatedAt, task.UpdatedAt, task.FinishedAt, task.DurationMS,
	)
	if err != nil {
		return 0, fmt.Errorf("写入任务失败: %w", err)
	}
	id, err := result.LastInsertId()
	if err != nil {
		return 0, fmt.Errorf("读取任务 ID 失败: %w", err)
	}
	return id, nil
}

// Update saves every mutable field of a task.
func (s *Store) Update(task Task) error {
	_, err := s.db.Exec(`UPDATE mr_tasks SET
		status = ?, stage = ?, percent = ?, message = ?, diff_stat = ?,
		report = ?, error = ?, worktree_path = ?, log_lines = ?,
		updated_at = ?, finished_at = ?, duration_ms = ?
		WHERE id = ?`,
		task.Status, task.Stage, task.Percent, task.Message, task.DiffStat,
		task.Report, task.Error, task.WorktreePath,
		strings.Join(task.LogLines, "\n"), task.UpdatedAt, task.FinishedAt,
		task.DurationMS, task.ID,
	)
	if err != nil {
		return fmt.Errorf("更新任务失败: %w", err)
	}
	return nil
}

// Get returns one task with its report and activity log.
func (s *Store) Get(id int64) (Task, error) {
	row := s.db.QueryRow(`SELECT id, repo_path, target_branch, base_branch,
		status, stage, percent, message, diff_stat, report, error,
		worktree_path, log_lines, created_at, updated_at, finished_at,
		duration_ms FROM mr_tasks WHERE id = ?`, id)
	task, err := scanTask(row)
	if err != nil {
		if err == sql.ErrNoRows {
			return Task{}, fmt.Errorf("未找到该分析任务")
		}
		return Task{}, fmt.Errorf("读取任务失败: %w", err)
	}
	return task, nil
}

// List returns recent tasks newest first. Reports and logs are left out so
// the list stays small; call Get for the full task.
func (s *Store) List(limit int) ([]Task, error) {
	if limit <= 0 {
		limit = 50
	}
	rows, err := s.db.Query(`SELECT id, repo_path, target_branch, base_branch,
		status, stage, percent, message, diff_stat, '' AS report, error,
		worktree_path, '' AS log_lines, created_at, updated_at, finished_at,
		duration_ms FROM mr_tasks ORDER BY id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, fmt.Errorf("查询任务失败: %w", err)
	}
	defer rows.Close()

	tasks := []Task{}
	for rows.Next() {
		task, err := scanTask(rows)
		if err != nil {
			return nil, fmt.Errorf("读取任务失败: %w", err)
		}
		tasks = append(tasks, task)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("查询任务失败: %w", err)
	}
	return tasks, nil
}

// Delete removes a task.
func (s *Store) Delete(id int64) error {
	if _, err := s.db.Exec("DELETE FROM mr_tasks WHERE id = ?", id); err != nil {
		return fmt.Errorf("删除任务失败: %w", err)
	}
	return nil
}

// RecoverInterrupted marks tasks a previous run left unfinished, since no
// process is working on them anymore.
func (s *Store) RecoverInterrupted(message string) (int64, error) {
	now := time.Now().Format(time.RFC3339)
	result, err := s.db.Exec(`UPDATE mr_tasks SET
		status = ?, stage = ?, error = ?, updated_at = ?, finished_at = ?
		WHERE status IN (?, ?)`,
		StatusFailed, StageDone, message, now, now, StatusPending, StatusRunning,
	)
	if err != nil {
		return 0, fmt.Errorf("恢复中断任务失败: %w", err)
	}
	return result.RowsAffected()
}

type scanner interface {
	Scan(dest ...any) error
}

func scanTask(row scanner) (Task, error) {
	var task Task
	var logs string
	err := row.Scan(
		&task.ID, &task.RepoPath, &task.TargetBranch, &task.BaseBranch,
		&task.Status, &task.Stage, &task.Percent, &task.Message,
		&task.DiffStat, &task.Report, &task.Error, &task.WorktreePath,
		&logs, &task.CreatedAt, &task.UpdatedAt, &task.FinishedAt,
		&task.DurationMS,
	)
	if err != nil {
		return Task{}, err
	}
	if logs != "" {
		task.LogLines = strings.Split(logs, "\n")
	}
	return task, nil
}
