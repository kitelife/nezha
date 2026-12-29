package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"

	"github.com/xiayf/nezha/internal/logoscode"
	"github.com/xiayf/nezha/internal/mr"
)

// mrProgress broadcasts a task snapshot whenever its state or report changes.
// The page subscribes to it; a background task never blocks on a page having
// the tool open.
var mrProgress = mygo.NewEvent[mr.Task]("mr:progress")

// MR runs branch-diff code reviews in the background.
type MR struct{}

const (
	mrBroadcastInterval = 250 * time.Millisecond
	mrPersistInterval   = time.Second
	mrMaxLogLines       = 120
	mrMaxReportBytes    = 400 << 10
)

type mrRun struct {
	task          mr.Task
	request       mr.Request
	engine        LogoscodeSettings
	cancel        context.CancelFunc
	lastBroadcast time.Time
	lastPersist   time.Time
}

type mrManager struct {
	store       *mr.Store
	dir         string
	agentConfig string

	mu     sync.Mutex
	runs   map[int64]*mrRun
	queue  []int64
	active int64
}

var (
	mrOnce sync.Once
	mrMgr  *mrManager
	mrErr  error
)

func getMRManager() (*mrManager, error) {
	mrOnce.Do(func() {
		dir, err := mygo.App.Path(mygo.PathUserData)
		if err != nil {
			mrErr = fmt.Errorf("获取数据目录失败: %w", err)
			return
		}
		store, err := mr.Open(filepath.Join(dir, "db", "mr.db"))
		if err != nil {
			mrErr = err
			return
		}
		if count, err := store.RecoverInterrupted("应用退出导致任务中断"); err != nil {
			log.Printf("mr: 恢复中断任务失败: %v", err)
		} else if count > 0 {
			log.Printf("mr: 将 %d 个中断任务标记为失败", count)
		}
		agentConfig := filepath.Join(dir, "mr", "review-agent.json")
		if err := mr.WriteReviewAgentConfig(agentConfig); err != nil {
			mrErr = fmt.Errorf("写入只读评审配置失败: %w", err)
			return
		}
		mrMgr = &mrManager{
			store:       store,
			dir:         filepath.Join(dir, "mr"),
			agentConfig: agentConfig,
			runs:        map[int64]*mrRun{},
		}
	})
	return mrMgr, mrErr
}

// ListProjects returns the saved projects so a review can be started from a
// project instead of picking its repository directory each time.
func (MR) ListProjects() ([]mr.Project, error) {
	manager, err := getMRManager()
	if err != nil {
		return nil, err
	}
	return manager.store.ListProjects()
}

// CreateProject validates and saves a new project.
func (MR) CreateProject(project mr.Project) (mr.Project, error) {
	manager, err := getMRManager()
	if err != nil {
		return mr.Project{}, err
	}
	project, err = mr.NormalizeProject(project)
	if err != nil {
		return mr.Project{}, err
	}
	if err := ensureProjectNameFree(manager, project, 0); err != nil {
		return mr.Project{}, err
	}
	id, err := manager.store.CreateProject(project)
	if err != nil {
		return mr.Project{}, err
	}
	return manager.store.GetProject(id)
}

// UpdateProject validates and saves edits to an existing project.
func (MR) UpdateProject(project mr.Project) (mr.Project, error) {
	manager, err := getMRManager()
	if err != nil {
		return mr.Project{}, err
	}
	if _, err := manager.store.GetProject(project.ID); err != nil {
		return mr.Project{}, err
	}
	project, err = mr.NormalizeProject(project)
	if err != nil {
		return mr.Project{}, err
	}
	if err := ensureProjectNameFree(manager, project, project.ID); err != nil {
		return mr.Project{}, err
	}
	if err := manager.store.UpdateProject(project); err != nil {
		return mr.Project{}, err
	}
	return manager.store.GetProject(project.ID)
}

// DeleteProject removes a saved project. Existing tasks keep their snapshot.
func (MR) DeleteProject(id int64) error {
	manager, err := getMRManager()
	if err != nil {
		return err
	}
	return manager.store.DeleteProject(id)
}

func ensureProjectNameFree(manager *mrManager, project mr.Project, selfID int64) error {
	projects, err := manager.store.ListProjects()
	if err != nil {
		return err
	}
	for _, existing := range projects {
		if existing.ID != selfID && strings.EqualFold(existing.Name, project.Name) {
			return fmt.Errorf("已存在同名项目: %s", project.Name)
		}
	}
	return nil
}

// Start validates the request, records a pending task and enqueues it. Tasks
// run one at a time in submission order; Start itself does not wait.
func (MR) Start(ctx context.Context, request mr.Request) (mr.Task, error) {
	manager, err := getMRManager()
	if err != nil {
		return mr.Task{}, err
	}
	request, err = request.Normalize()
	if err != nil {
		return mr.Task{}, err
	}
	settings, err := loadToolSettings()
	if err != nil {
		return mr.Task{}, err
	}
	engine := settings.AI.Logoscode
	if _, err := logoscode.Resolve(engine.Command); err != nil {
		return mr.Task{}, err
	}

	now := time.Now().Format(time.RFC3339)
	task := mr.Task{
		RepoPath:     request.RepoPath,
		TargetBranch: request.TargetBranch,
		BaseBranch:   request.BaseBranch,
		Status:       mr.StatusPending,
		Stage:        mr.StageQueued,
		Message:      "排队中…",
		CreatedAt:    now,
		UpdatedAt:    now,
	}
	id, err := manager.store.Create(task)
	if err != nil {
		return mr.Task{}, err
	}
	task.ID = id
	task.WorktreePath = manager.worktreePath(id)
	if err := manager.store.Update(task); err != nil {
		_ = manager.store.Delete(id)
		return mr.Task{}, err
	}

	manager.enqueue(task, request, engine)
	return task, nil
}

// List returns recent tasks, newest first.
func (MR) List() ([]mr.Task, error) {
	manager, err := getMRManager()
	if err != nil {
		return nil, err
	}
	return manager.store.List(50)
}

// Get returns one task with its report and activity log.
func (MR) Get(id int64) (mr.Task, error) {
	manager, err := getMRManager()
	if err != nil {
		return mr.Task{}, err
	}
	return manager.store.Get(id)
}

// Cancel stops a running task, or drops a queued one immediately.
func (MR) Cancel(id int64) error {
	manager, err := getMRManager()
	if err != nil {
		return err
	}
	return manager.cancel(id)
}

// Delete removes a finished task, its worktree and its files.
func (MR) Delete(id int64) error {
	manager, err := getMRManager()
	if err != nil {
		return err
	}
	manager.mu.Lock()
	_, running := manager.runs[id]
	manager.mu.Unlock()
	if running {
		return fmt.Errorf("任务正在排队或运行，请先取消")
	}
	task, err := manager.store.Get(id)
	if err != nil {
		return err
	}
	worktree := task.WorktreePath
	if worktree == "" {
		worktree = manager.worktreePath(id)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	if repo, err := mr.ResolveRepo(ctx, task.RepoPath); err == nil {
		_ = repo.RemoveWorktree(ctx, worktree)
	} else {
		_ = os.RemoveAll(worktree)
	}
	cancel()
	if err := os.RemoveAll(manager.taskDir(id)); err != nil {
		log.Printf("mr: 清理任务目录失败 任务=%d: %v", id, err)
	}
	return manager.store.Delete(id)
}

// OpenWorkspace opens the task's worktree in the system file manager.
func (MR) OpenWorkspace(id int64) error {
	manager, err := getMRManager()
	if err != nil {
		return err
	}
	task, err := manager.store.Get(id)
	if err != nil {
		return err
	}
	if task.WorktreePath == "" {
		return fmt.Errorf("该任务没有工作区")
	}
	if info, err := os.Stat(task.WorktreePath); err != nil || !info.IsDir() {
		return fmt.Errorf("工作区已不存在: %s", task.WorktreePath)
	}
	return mygo.Shell.OpenPath(task.WorktreePath)
}

type updateKind int

const (
	updateQuiet updateKind = iota
	updateStage
	updateFinal
)

func (m *mrManager) run(ctx context.Context, id int64, request mr.Request, engine LogoscodeSettings) {
	started := time.Now()
	defer m.finish(id, started)
	defer func() {
		if recovered := recover(); recovered != nil {
			m.fail(id, fmt.Errorf("分析任务异常: %v", recovered))
		}
	}()

	m.stage(id, mr.StageValidating, 5, "校验代码库…")
	repo, err := mr.ResolveRepo(ctx, request.RepoPath)
	if err != nil {
		m.fail(id, err)
		return
	}
	m.logf(id, "仓库: %s（远程: %s）", repo.Root, repo.Remote)

	m.stage(id, mr.StageChecking, 15, "确认远程分支…")
	exists, err := repo.BranchExists(ctx, request.TargetBranch)
	if err != nil {
		m.fail(id, err)
		return
	}
	if !exists {
		m.fail(id, fmt.Errorf("远程仓库 %s 不存在分支 %s", repo.Remote, request.TargetBranch))
		return
	}
	m.logf(id, "目标分支存在: %s/%s", repo.Remote, request.TargetBranch)

	branches := []string{request.TargetBranch}
	baseExists, err := repo.BranchExists(ctx, request.BaseBranch)
	if err != nil {
		m.fail(id, err)
		return
	}
	if baseExists {
		branches = append(branches, request.BaseBranch)
	} else {
		m.logf(id, "远程没有 %s/%s，尝试使用本地分支", repo.Remote, request.BaseBranch)
	}
	if err := repo.Fetch(ctx, branches...); err != nil {
		m.fail(id, err)
		return
	}
	baseRef, err := repo.ResolveRef(ctx, request.BaseBranch)
	if err != nil {
		m.fail(id, fmt.Errorf("%w；如果默认分支是 main，请把比对分支改为 main", err))
		return
	}
	m.logf(id, "比对基线: %s", baseRef)

	m.stage(id, mr.StagePreparing, 25, "创建 worktree…")
	worktree := m.worktreePath(id)
	if err := repo.AddWorktree(ctx, worktree, repo.RemoteRef(request.TargetBranch)); err != nil {
		m.fail(id, err)
		return
	}
	m.update(id, func(task *mr.Task) {
		task.WorktreePath = worktree
	}, updateStage)
	m.logf(id, "工作区: %s", worktree)
	if renamed := mr.NeutralizeInstructionFiles(worktree); len(renamed) > 0 {
		m.logf(id, "项目说明文件按不可信数据处理: %s", strings.Join(renamed, ", "))
	}

	m.stage(id, mr.StageDiffing, 35, "生成 diff…")
	diffCtx, cancelDiff := context.WithTimeout(ctx, 5*time.Minute)
	diff, err := repo.Diff(diffCtx, worktree, baseRef)
	cancelDiff()
	if err != nil {
		m.fail(id, err)
		return
	}
	patchPath := filepath.Join(m.taskDir(id), "review.diff")
	if err := writeFile(patchPath, diff.Patch); err != nil {
		m.fail(id, fmt.Errorf("写入 diff 失败: %w", err))
		return
	}
	m.update(id, func(task *mr.Task) {
		task.DiffStat = diff.Stat
	}, updateStage)
	m.logf(id, "变更 %d 个文件%s", len(diff.Files), truncatedNote(diff.Truncated))

	prompt := mr.ReviewPrompt(mr.ReviewInput{
		TargetBranch:     request.TargetBranch,
		BaseBranch:       request.BaseBranch,
		BaseRef:          baseRef,
		Stat:             diff.Stat,
		Files:            diff.Files,
		Commits:          diff.Commits,
		CommitsTruncated: diff.CommitsTruncated,
		DiffFile:         filepath.Base(patchPath),
		PatchAttached:    diff.Patch != "",
		Truncated:        diff.Truncated,
	})
	m.stage(id, mr.StageReviewing, 40, "AI 评审中…")
	filter := mr.NewReportFilter()
	err = mr.Review(ctx, mr.ReviewConfig{
		Command:     engine.Command,
		Model:       engine.Model,
		ExtraArgs:   engine.ExtraArgs,
		Worktree:    worktree,
		Title:       fmt.Sprintf("MR 分析 #%d %s→%s", id, request.TargetBranch, request.BaseBranch),
		PatchPath:   patchPath,
		AgentConfig: m.agentConfig,
		Prompt:      prompt,
		OnText: func(delta string) error {
			if err := ctx.Err(); err != nil {
				return err
			}
			if chunk := filter.Write(delta); chunk != "" {
				m.appendReport(id, chunk)
			}
			return nil
		},
		OnTool: func(tool logoscode.Tool) {
			m.logf(id, "%s", describeTool(tool))
		},
	})
	if err != nil {
		m.fail(id, err)
		return
	}
	if rest := filter.Finish(); rest != "" {
		m.appendReport(id, rest)
	}

	if task, ok := m.snapshot(id); ok {
		if strings.TrimSpace(task.Report) == "" {
			m.fail(id, fmt.Errorf("logoscode 未返回报告内容"))
			return
		}
		if err := writeFile(filepath.Join(m.taskDir(id), "report.md"), task.Report); err != nil {
			log.Printf("mr: 写入报告文件失败 任务=%d: %v", id, err)
		}
	}
	m.update(id, func(task *mr.Task) {
		task.Status = mr.StatusSuccess
		task.Stage = mr.StageDone
		task.Percent = 100
		task.Message = "分析完成"
		task.Error = ""
		task.FinishedAt = time.Now().Format(time.RFC3339)
	}, updateFinal)
	log.Printf("mr: 任务 #%d 完成 耗时=%s", id, time.Since(started).Round(time.Second))
}

func (m *mrManager) stage(id int64, stage string, percent int, message string) {
	m.update(id, func(task *mr.Task) {
		task.Status = mr.StatusRunning
		task.Stage = stage
		task.Percent = percent
		task.Message = message
	}, updateStage)
}

func (m *mrManager) fail(id int64, err error) {
	canceled := errors.Is(err, context.Canceled)
	now := time.Now().Format(time.RFC3339)
	m.update(id, func(task *mr.Task) {
		task.Stage = mr.StageDone
		if canceled {
			task.Status = mr.StatusCanceled
			task.Message = "已取消"
			task.Error = ""
		} else {
			task.Status = mr.StatusFailed
			task.Message = "分析失败"
			task.Error = err.Error()
		}
		task.FinishedAt = now
	}, updateFinal)
	if canceled {
		log.Printf("mr: 任务 #%d 已取消", id)
	} else {
		log.Printf("mr: 任务 #%d 失败: %v", id, err)
	}
}

// finish records the elapsed time, forgets the in-memory run and starts the
// next queued task.
func (m *mrManager) finish(id int64, started time.Time) {
	m.update(id, func(task *mr.Task) {
		task.DurationMS = time.Since(started).Milliseconds()
	}, updateFinal)
	m.mu.Lock()
	run := m.runs[id]
	if run != nil {
		if run.cancel != nil {
			run.cancel()
		}
		delete(m.runs, id)
	}
	if m.active == id {
		m.active = 0
	}
	m.mu.Unlock()
	m.pump()
}

// snapshot returns the live task. Unlike Get it includes report text that has
// not reached the database yet.
func (m *mrManager) snapshot(id int64) (mr.Task, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	run := m.runs[id]
	if run == nil {
		return mr.Task{}, false
	}
	task := run.task
	task.LogLines = append([]string(nil), run.task.LogLines...)
	return task, true
}

func (m *mrManager) appendReport(id int64, delta string) {
	m.update(id, func(task *mr.Task) {
		if len(task.Report) >= mrMaxReportBytes {
			return
		}
		room := mrMaxReportBytes - len(task.Report)
		if len(delta) > room {
			delta = delta[:room]
		}
		task.Report += delta
		task.Percent = reportPercent(task.Report)
	}, updateQuiet)
}

func reportPercent(report string) int {
	// The report has no known total size; grow towards 95% as it arrives.
	percent := 40 + len(report)/200
	if percent > 95 {
		percent = 95
	}
	return percent
}

func (m *mrManager) logf(id int64, format string, args ...any) {
	line := fmt.Sprintf(format, args...)
	line = strings.Join(strings.Fields(line), " ")
	if len(line) > 300 {
		line = line[:300] + "…"
	}
	m.update(id, func(task *mr.Task) {
		task.LogLines = append(task.LogLines, line)
		if len(task.LogLines) > mrMaxLogLines {
			task.LogLines = task.LogLines[len(task.LogLines)-mrMaxLogLines:]
		}
	}, updateQuiet)
}

// update applies fn to the in-memory task and throttles broadcasting and
// persisting so streaming a report does not hammer the page or SQLite.
func (m *mrManager) update(id int64, fn func(*mr.Task), kind updateKind) {
	m.mu.Lock()
	run := m.runs[id]
	if run == nil {
		m.mu.Unlock()
		return
	}
	fn(&run.task)
	run.task.UpdatedAt = time.Now().Format(time.RFC3339)
	snapshot := run.task
	snapshot.LogLines = append([]string(nil), run.task.LogLines...)

	now := time.Now()
	broadcast := kind != updateQuiet || now.Sub(run.lastBroadcast) >= mrBroadcastInterval
	persist := kind != updateQuiet || now.Sub(run.lastPersist) >= mrPersistInterval
	if broadcast {
		run.lastBroadcast = now
	}
	if persist {
		run.lastPersist = now
	}
	m.mu.Unlock()

	if broadcast {
		if err := mrProgress.Broadcast(snapshot); err != nil {
			log.Printf("mr: 广播任务状态失败 任务=%d: %v", id, err)
		}
	}
	if persist {
		if err := m.store.Update(snapshot); err != nil {
			log.Printf("mr: 保存任务状态失败 任务=%d: %v", id, err)
		}
	}
}

func (m *mrManager) enqueue(task mr.Task, request mr.Request, engine LogoscodeSettings) {
	m.mu.Lock()
	m.runs[task.ID] = &mrRun{task: task, request: request, engine: engine}
	m.queue = append(m.queue, task.ID)
	m.mu.Unlock()
	log.Printf("mr: 任务 #%d 入队 仓库=%s 目标=%s 比对=%s", task.ID, task.RepoPath, task.TargetBranch, task.BaseBranch)
	if err := mrProgress.Broadcast(task); err != nil {
		log.Printf("mr: 广播任务状态失败 任务=%d: %v", task.ID, err)
	}
	m.pump()
}

// pump starts the next queued task when the worker is idle. One review runs
// at a time, in the order they were submitted.
func (m *mrManager) pump() {
	m.mu.Lock()
	if m.active != 0 {
		m.mu.Unlock()
		return
	}
	for len(m.queue) > 0 {
		id := m.queue[0]
		m.queue = m.queue[1:]
		run := m.runs[id]
		if run == nil || run.task.Done() {
			continue
		}
		ctx, cancel := context.WithCancel(context.Background())
		run.cancel = cancel
		m.active = id
		request, engine := run.request, run.engine
		m.mu.Unlock()
		log.Printf("mr: 任务 #%d 开始 仓库=%s 目标=%s 比对=%s", id, run.task.RepoPath, run.task.TargetBranch, run.task.BaseBranch)
		go m.run(ctx, id, request, engine)
		return
	}
	m.mu.Unlock()
}

func (m *mrManager) cancel(id int64) error {
	m.mu.Lock()
	run := m.runs[id]
	if run == nil || run.task.Done() {
		m.mu.Unlock()
		return fmt.Errorf("任务未在排队或运行")
	}
	active := m.active == id
	if !active {
		m.queue = removeID(m.queue, id)
	}
	cancel := run.cancel
	m.mu.Unlock()

	if active {
		if cancel != nil {
			cancel()
		}
		m.update(id, func(task *mr.Task) {
			task.Message = "正在取消…"
		}, updateStage)
		return nil
	}

	now := time.Now().Format(time.RFC3339)
	m.update(id, func(task *mr.Task) {
		task.Status = mr.StatusCanceled
		task.Stage = mr.StageDone
		task.Message = "已取消"
		task.Error = ""
		task.FinishedAt = now
	}, updateFinal)
	m.mu.Lock()
	if run := m.runs[id]; run != nil {
		if run.cancel != nil {
			run.cancel()
		}
		delete(m.runs, id)
	}
	m.mu.Unlock()
	log.Printf("mr: 任务 #%d 已从队列取消", id)
	return nil
}

func removeID(ids []int64, id int64) []int64 {
	next := make([]int64, 0, len(ids))
	for _, item := range ids {
		if item != id {
			next = append(next, item)
		}
	}
	return next
}

func (m *mrManager) taskDir(id int64) string {
	return filepath.Join(m.dir, "tasks", fmt.Sprintf("task-%d", id))
}

func (m *mrManager) worktreePath(id int64) string {
	return filepath.Join(m.taskDir(id), "worktree")
}

func describeTool(tool logoscode.Tool) string {
	verb := "调用工具"
	switch tool.Name {
	case "read":
		verb = "读取"
	case "grep", "glob":
		verb = "查找"
	case "bash":
		verb = "执行"
	case "list":
		verb = "列出"
	case "webfetch":
		verb = "抓取"
	case "skill":
		verb = "加载技能"
	case "edit", "write", "patch":
		verb = "修改"
	case "task":
		verb = "子任务"
	case "todowrite", "todoread":
		verb = "计划"
	}
	if tool.Title == "" {
		return verb + " " + tool.Name
	}
	return verb + " " + tool.Title
}

func truncatedNote(truncated bool) string {
	if truncated {
		return "（diff 已截断）"
	}
	return ""
}

func writeFile(path, content string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(content), 0o600)
}
