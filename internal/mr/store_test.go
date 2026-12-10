package mr

import (
	"path/filepath"
	"testing"
)

func TestStoreLifecycle(t *testing.T) {
	path := filepath.Join(t.TempDir(), "db", "mr.db")
	store, err := Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer store.Close()

	task := Task{
		RepoPath:     "/tmp/repo",
		TargetBranch: "feature",
		BaseBranch:   "master",
		Status:       StatusPending,
		Stage:        StageQueued,
		Message:      "排队中…",
		LogLines:     []string{"a", "b"},
		CreatedAt:    "2026-01-01T00:00:00Z",
		UpdatedAt:    "2026-01-01T00:00:00Z",
	}
	id, err := store.Create(task)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	task.ID = id
	task.Status = StatusSuccess
	task.Stage = StageDone
	task.Percent = 100
	task.Report = "# 报告\n没有发现问题。"
	task.DiffStat = " a.txt | 1 +"
	task.WorktreePath = "/tmp/wt"
	task.FinishedAt = "2026-01-01T00:01:00Z"
	task.DurationMS = 60000
	if err := store.Update(task); err != nil {
		t.Fatalf("Update: %v", err)
	}

	got, err := store.Get(id)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.Report != task.Report || got.DiffStat != task.DiffStat {
		t.Errorf("Get = %+v", got)
	}
	if len(got.LogLines) != 2 || got.LogLines[0] != "a" {
		t.Errorf("log lines = %q", got.LogLines)
	}

	// The list keeps reports out so many rows stay cheap to load.
	list, err := store.List(10)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(list) != 1 || list[0].ID != id {
		t.Fatalf("List = %+v", list)
	}
	if list[0].Report != "" || len(list[0].LogLines) != 0 {
		t.Errorf("List carried the report: %+v", list[0])
	}

	if _, err := store.Get(999); err == nil {
		t.Error("Get found a missing task")
	}
	if err := store.Delete(id); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if _, err := store.Get(id); err == nil {
		t.Error("Get found a deleted task")
	}
}

func TestRecoverInterrupted(t *testing.T) {
	store, err := Open(filepath.Join(t.TempDir(), "mr.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer store.Close()

	runningID, _ := store.Create(Task{Status: StatusRunning, Stage: StageReviewing, CreatedAt: "t", UpdatedAt: "t"})
	pendingID, _ := store.Create(Task{Status: StatusPending, Stage: StageQueued, CreatedAt: "t", UpdatedAt: "t"})
	doneID, _ := store.Create(Task{Status: StatusSuccess, Stage: StageDone, CreatedAt: "t", UpdatedAt: "t"})

	count, err := store.RecoverInterrupted("任务中断")
	if err != nil {
		t.Fatalf("RecoverInterrupted: %v", err)
	}
	if count != 2 {
		t.Errorf("recovered %d tasks, want 2", count)
	}
	for _, id := range []int64{runningID, pendingID} {
		task, err := store.Get(id)
		if err != nil {
			t.Fatalf("Get %d: %v", id, err)
		}
		if task.Status != StatusFailed || task.Error != "任务中断" || task.FinishedAt == "" {
			t.Errorf("task %d = %+v", id, task)
		}
	}
	task, _ := store.Get(doneID)
	if task.Status != StatusSuccess {
		t.Errorf("finished task was changed: %+v", task)
	}
}
