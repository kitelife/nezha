import { useEffect, useState } from "react";
import {
  ArrowLeft,
  FolderOpen,
  GitPullRequest,
  Pencil,
  Play,
  Plus,
  RefreshCw,
  Square,
  Trash2,
} from "lucide-react";

import { Desktop, Files, MR, events } from "../mygo";
import type { Project, Task } from "../mygo";
import { errorMessage } from "../lib/errors";
import { renderMarkdown } from "../lib/markdown";
import { useToast } from "../components/Toast";
import { Banner, PageHeader } from "../components/ui";
import { Button } from "../components/arc/button/button";
import { Dialog, DialogContent } from "../components/arc/dialog/dialog";
import { Input } from "../components/arc/input/input";
import { Select } from "../components/arc/select/select";
import { EmptyState } from "../components/arc/empty-state/empty-state";
import { Progress } from "../components/arc/progress/progress";

const STAGES = [
  { key: "queued", label: "排队等待" },
  { key: "validating", label: "校验仓库" },
  { key: "checking_remote", label: "确认分支" },
  { key: "preparing_worktree", label: "准备工作区" },
  { key: "diffing", label: "生成 diff" },
  { key: "reviewing", label: "AI 评审" },
  { key: "done", label: "完成" },
];

const STATUS_LABELS: Record<string, string> = {
  pending: "排队中",
  running: "分析中",
  success: "已完成",
  failed: "失败",
  canceled: "已取消",
};

function stageIndex(stage: string): number {
  const index = STAGES.findIndex((item) => item.key === stage);
  return index < 0 ? 0 : index;
}

function isRunning(task: Task | null | undefined): boolean {
  return !!task && (task.status === "running" || task.status === "pending");
}

function formatDuration(ms: number): string {
  if (!ms || ms < 0) return "";
  const seconds = Math.round(ms / 1000);
  if (seconds < 60) return `${seconds} 秒`;
  const minutes = Math.floor(seconds / 60);
  const rest = seconds % 60;
  if (minutes < 60) return rest ? `${minutes} 分 ${rest} 秒` : `${minutes} 分`;
  const hours = Math.floor(minutes / 60);
  return `${hours} 小时 ${minutes % 60} 分`;
}

function formatTime(value: string): string {
  if (!value) return "";
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return value;
  return date.toLocaleString("zh-CN", { hour12: false });
}

function projectName(repoPath: string): string {
  const trimmed = repoPath.replace(/[\\/]+$/, "");
  const parts = trimmed.split(/[\\/]/);
  return parts[parts.length - 1] || trimmed || "未知项目";
}

function upsert(list: Task[], task: Task): Task[] {
  const index = list.findIndex((item) => item.id === task.id);
  if (index < 0) return [task, ...list];
  const next = list.slice();
  next[index] = { ...next[index], ...task };
  return next;
}

function StatusBadge({ status }: { status: string }) {
  return (
    <span className="mr-status" data-status={status}>
      {STATUS_LABELS[status] ?? status}
    </span>
  );
}

function StageTrack({ task }: { task: Task }) {
  const current = stageIndex(task.stage);
  return (
    <ol className="mr-stages">
      {STAGES.map((stage, index) => (
        <li
          key={stage.key}
          className="mr-stage"
          data-state={index < current ? "done" : index === current ? "active" : "todo"}
        >
          <span className="mr-stage-dot" aria-hidden="true" />
          <span className="mr-stage-label">{stage.label}</span>
        </li>
      ))}
    </ol>
  );
}

function TaskDetail({ task }: { task: Task }) {
  return (
    <div className="mr-detail mr-report-full">
      <div className="mr-detail-meta">
        <span className="mr-project" title={task.repo_path}>
          {projectName(task.repo_path)}
        </span>
        <StatusBadge status={task.status} />
        <span className="muted">{formatTime(task.created_at)}</span>
        {task.duration_ms > 0 ? <span className="muted">耗时 {formatDuration(task.duration_ms)}</span> : null}
      </div>
      {task.error ? <Banner ok={false}>{task.error}</Banner> : null}
      {task.diff_stat ? (
        <div className="mr-block">
          <h3>变更统计</h3>
          <pre className="mr-diffstat">{task.diff_stat}</pre>
        </div>
      ) : null}
      <div className="mr-block">
        <h3>分析报告</h3>
        {task.report.trim() ? (
          <div className="mr-report" dangerouslySetInnerHTML={{ __html: renderMarkdown(task.report) }} />
        ) : (
          <p className="muted">
            {task.status === "pending" ? "排队等待分析…" : isRunning(task) ? "报告生成中…" : "暂无报告内容"}
          </p>
        )}
      </div>
      {task.log_lines.length > 0 ? (
        <div className="mr-block">
          <h3>分析活动</h3>
          <ul className="mr-logs">
            {task.log_lines.map((line, index) => (
              <li key={`${index}-${line}`}>{line}</li>
            ))}
          </ul>
        </div>
      ) : null}
    </div>
  );
}

function MrAnalysis() {
  const toast = useToast();
  const [projects, setProjects] = useState<Project[]>([]);
  const [projectId, setProjectId] = useState<number | null>(null);
  const [projectsOpen, setProjectsOpen] = useState(false);
  const [editingProjectId, setEditingProjectId] = useState<number | null>(null);
  const [projectNameInput, setProjectNameInput] = useState("");
  const [projectPathInput, setProjectPathInput] = useState("");
  const [savingProject, setSavingProject] = useState(false);
  const [targetBranch, setTargetBranch] = useState("");
  const [baseBranch, setBaseBranch] = useState("master");
  const [tasks, setTasks] = useState<Task[]>([]);
  const [selectedId, setSelectedId] = useState<number | null>(null);
  const [running, setRunning] = useState(false);
  const [reportTask, setReportTask] = useState<Task | null>(null);

  const selected = tasks.find((task) => task.id === selectedId) ?? null;
  const selectedProject = projects.find((project) => project.id === projectId) ?? null;
  const busy = tasks.some((task) => task.status === "running" || task.status === "pending");

  const loadProjects = async () => {
    try {
      const list = await MR.listProjects();
      setProjects(list);
      setProjectId((prev) => (prev !== null && list.some((project) => project.id === prev) ? prev : list[0]?.id ?? null));
    } catch (e) {
      toast.show("error", `加载项目失败：${errorMessage(e)}`);
    }
  };

  const load = async () => {
    try {
      const list = await MR.list();
      setTasks(list);
      const nextId = selectedId ?? list[0]?.id ?? null;
      setSelectedId(nextId);
      const chosen = list.find((task) => task.id === nextId);
      // The list leaves reports out, so fetch the selected task in full.
      if (chosen && !isRunning(chosen)) {
        const full = await MR.get(chosen.id);
        setTasks((prev) => upsert(prev, full));
      }
    } catch (e) {
      toast.show("error", `加载任务失败：${errorMessage(e)}`);
    }
  };

  useEffect(() => {
    void load();
    void loadProjects();
    const off = events.mrProgress.on((task) => {
      setTasks((prev) => upsert(prev, task));
      setReportTask((prev) => (prev && prev.id === task.id ? { ...prev, ...task } : prev));
      setSelectedId((prev) => prev ?? task.id);
    });
    return off;
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  const pickProjectPath = async () => {
    try {
      const selectedPath = await Files.pickFolder();
      if (selectedPath) setProjectPathInput(selectedPath);
    } catch (e) {
      toast.show("error", `选择目录失败：${errorMessage(e)}`);
    }
  };

  const resetProjectForm = () => {
    setEditingProjectId(null);
    setProjectNameInput("");
    setProjectPathInput("");
  };

  const editProject = (project: Project) => {
    setEditingProjectId(project.id);
    setProjectNameInput(project.name);
    setProjectPathInput(project.repo_path);
  };

  const saveProject = async () => {
    if (!projectNameInput.trim()) {
      toast.show("warning", "请填写项目名称");
      return;
    }
    if (!projectPathInput.trim()) {
      toast.show("warning", "请选择代码库目录");
      return;
    }
    setSavingProject(true);
    try {
      const saved =
        editingProjectId === null
          ? await MR.createProject({ id: 0, name: projectNameInput.trim(), repo_path: projectPathInput.trim(), created_at: "", updated_at: "" })
          : await MR.updateProject({
              id: editingProjectId,
              name: projectNameInput.trim(),
              repo_path: projectPathInput.trim(),
              created_at: "",
              updated_at: "",
            });
      setProjects((prev) => {
        const next = prev.some((project) => project.id === saved.id)
          ? prev.map((project) => (project.id === saved.id ? saved : project))
          : [...prev, saved];
        return next.sort((a, b) => a.name.localeCompare(b.name, "zh-CN"));
      });
      setProjectId(saved.id);
      resetProjectForm();
      toast.show("success", editingProjectId === null ? "项目已添加" : "项目已更新");
    } catch (e) {
      toast.show("error", `${editingProjectId === null ? "添加" : "更新"}项目失败：${errorMessage(e)}`);
    } finally {
      setSavingProject(false);
    }
  };

  const removeProject = async (project: Project) => {
    try {
      await MR.deleteProject(project.id);
      setProjects((prev) => prev.filter((item) => item.id !== project.id));
      setProjectId((prev) => (prev === project.id ? null : prev));
      if (editingProjectId === project.id) resetProjectForm();
      toast.show("success", "项目已删除");
    } catch (e) {
      toast.show("error", `删除项目失败：${errorMessage(e)}`);
    }
  };

  const start = async () => {
    if (!selectedProject) {
      toast.show("warning", "请先选择项目，可在「项目管理」中添加");
      return;
    }
    if (!targetBranch.trim()) {
      toast.show("warning", "请填写目标分支");
      return;
    }
    setRunning(true);
    try {
      const task = await MR.start({
        repo_path: selectedProject.repo_path,
        target_branch: targetBranch.trim(),
        base_branch: baseBranch.trim() || "master",
      });
      setTasks((prev) => upsert(prev, task));
      setSelectedId(task.id);
      setTargetBranch("");
      setBaseBranch("master");
      toast.show("success", busy ? "已加入队列，将按提交顺序分析" : "已开始分析");
    } catch (e) {
      toast.show("error", `开始分析失败：${errorMessage(e)}`);
    } finally {
      setRunning(false);
    }
  };

  const select = async (task: Task) => {
    setSelectedId(task.id);
    if (isRunning(task)) return;
    try {
      const full = await MR.get(task.id);
      setTasks((prev) => upsert(prev, full));
    } catch (e) {
      toast.show("error", `读取任务失败：${errorMessage(e)}`);
    }
  };

  const cancel = async (task: Task) => {
    try {
      await MR.cancel(task.id);
      toast.show("success", "已请求取消");
    } catch (e) {
      toast.show("error", `取消失败：${errorMessage(e)}`);
    }
  };

  const remove = async (task: Task) => {
    try {
      await MR.delete(task.id);
      setTasks((prev) => prev.filter((item) => item.id !== task.id));
      setSelectedId((prev) => (prev === task.id ? null : prev));
      setReportTask((prev) => (prev?.id === task.id ? null : prev));
      toast.show("success", "已删除任务");
    } catch (e) {
      toast.show("error", `删除失败：${errorMessage(e)}`);
    }
  };

  const copyReport = async (task: Task) => {
    if (!task.report.trim()) {
      toast.show("warning", "报告尚未生成");
      return;
    }
    try {
      await Desktop.copyText(task.report);
      toast.show("success", "报告已复制");
    } catch (e) {
      toast.show("error", `复制失败：${errorMessage(e)}`);
    }
  };

  const openReport = async (task: Task) => {
    setReportTask(task);
    if (isRunning(task)) return;
    try {
      const full = await MR.get(task.id);
      setReportTask(full);
      setTasks((prev) => upsert(prev, full));
    } catch (e) {
      toast.show("error", `读取任务失败：${errorMessage(e)}`);
    }
  };

  if (reportTask) {
    return (
      <div className="page">
        <PageHeader
          title={`${reportTask.target_branch} → ${reportTask.base_branch}`}
          hint={`${projectName(reportTask.repo_path)} · 任务 #${reportTask.id} · ${formatTime(reportTask.created_at)} · ${STATUS_LABELS[reportTask.status] ?? reportTask.status}`}
        >
          <div className="row row-wrap">
            <Button variant="ghost" onClick={() => setReportTask(null)}>
              <ArrowLeft size={16} />
              返回
            </Button>
            {reportTask.report.trim() ? (
              <Button variant="ghost" onClick={() => copyReport(reportTask)}>
                复制报告
              </Button>
            ) : null}
            {reportTask.worktree_path ? (
              <Button
                variant="ghost"
                onClick={() => MR.openWorkspace(reportTask.id).catch((e) => toast.show("error", errorMessage(e)))}
              >
                <FolderOpen size={16} />
                工作区
              </Button>
            ) : null}
            {isRunning(reportTask) ? (
              <Button variant="secondary" onClick={() => cancel(reportTask)}>
                <Square size={14} />
                取消
              </Button>
            ) : (
              <Button variant="ghost" onClick={() => remove(reportTask)} aria-label="删除任务">
                <Trash2 size={16} />
                删除
              </Button>
            )}
          </div>
        </PageHeader>
        <section className="card">
          <TaskDetail task={reportTask} />
        </section>
      </div>
    );
  }

  return (
    <div className="page">
      <PageHeader title="MR 分析" hint="对远程分支与基线分支之间的 diff 做一次资深工程师视角的代码评审。">
        <Button variant="ghost" onClick={load} disabled={running} aria-label="刷新任务">
          <RefreshCw size={16} />
        </Button>
      </PageHeader>

      <section className="card">
        <div className="mr-repo-row">
          <Select
            label="项目"
            placeholder={projects.length === 0 ? "暂无项目" : "选择项目"}
            options={projects.map((project) => ({ value: String(project.id), label: project.name }))}
            value={selectedProject ? String(selectedProject.id) : ""}
            onValueChange={(value) => setProjectId(Number(value))}
            disabled={projects.length === 0}
          />
          <Button
            variant="secondary"
            onClick={() => {
              resetProjectForm();
              setProjectsOpen(true);
            }}
          >
            <Pencil size={16} />
            项目管理
          </Button>
        </div>
        {selectedProject ? (
          <p className="section-note" title={selectedProject.repo_path}>
            代码库目录：{selectedProject.repo_path}
          </p>
        ) : (
          <p className="section-note">还没有项目，请点击「项目管理」添加代码库目录；分析在独立 worktree 中进行，不会改动当前工作区。</p>
        )}
        <div className="grid grid-2">
          <Input
            label="目标分支"
            description="需要评审的远程分支。"
            value={targetBranch}
            onChange={(event) => setTargetBranch(event.currentTarget.value)}
            placeholder="feature/xxx"
          />
          <Input
            label="比对分支"
            description="作为基线的分支，默认 master。"
            value={baseBranch}
            onChange={(event) => setBaseBranch(event.currentTarget.value)}
            placeholder="master"
          />
        </div>
        <div className="row row-end">
          <Button size="lg" loading={running} onClick={start}>
            <Play size={16} />
            开始分析
          </Button>
        </div>
        <p className="section-note">评审使用「设置 · AI 模型」中配置的 Agent CLI 命令与参数；分析在独立 worktree 中运行，不会改动当前工作区。任务按提交顺序排队，同一时间只分析一个。</p>
        {busy ? <p className="section-note">已有任务进行中，新提交的任务将排队等待。</p> : null}
      </section>

      {selected ? (
        <section className="card">
          <div className="card-head">
            <div>
              <h2>
                {selected.target_branch} <span className="muted">→</span> {selected.base_branch}
              </h2>
              <p className="section-note">
                <span title={selected.repo_path}>{projectName(selected.repo_path)}</span> · 任务 #{selected.id} · {formatTime(selected.created_at)}
              </p>
            </div>
            <div className="row row-wrap">
              <StatusBadge status={selected.status} />
              {isRunning(selected) ? (
                <Button size="sm" variant="secondary" onClick={() => cancel(selected)}>
                  <Square size={14} />
                  取消
                </Button>
              ) : null}
              {selected.worktree_path ? (
                <Button size="sm" variant="ghost" onClick={() => MR.openWorkspace(selected.id).catch((e) => toast.show("error", errorMessage(e)))}>
                  <FolderOpen size={14} />
                  工作区
                </Button>
              ) : null}
              <Button size="sm" variant="ghost" onClick={() => openReport(selected)}>
                查看报告
              </Button>
              {selected.report.trim() ? (
                <Button size="sm" variant="ghost" onClick={() => copyReport(selected)}>
                  复制报告
                </Button>
              ) : null}
              {!isRunning(selected) ? (
                <Button
                  size="sm"
                  variant="ghost"
                  onClick={() => remove(selected)}
                  aria-label="删除任务"
                >
                  <Trash2 size={14} />
                </Button>
              ) : null}
            </div>
          </div>

          <StageTrack task={selected} />

          <Progress label={selected.message || "分析中"} value={selected.percent} max={100} showValue={selected.status !== "failed" && selected.status !== "canceled"} />

          {selected.error ? <Banner ok={false}>{selected.error}</Banner> : null}

          <div className="mr-columns">
            <div className="mr-block">
              <h3>变更统计</h3>
              {selected.diff_stat ? (
                <pre className="mr-diffstat">{selected.diff_stat}</pre>
              ) : (
                <p className="muted">生成 diff 后显示。</p>
              )}
            </div>
            <aside className="mr-side">
              <div className="mr-block">
                <h3>分析活动</h3>
                {selected.log_lines.length > 0 ? (
                  <ul className="mr-logs">
                    {selected.log_lines.slice(-8).map((line, index) => (
                      <li key={`${index}-${line}`}>{line}</li>
                    ))}
                  </ul>
                ) : (
                  <p className="muted">等待任务开始…</p>
                )}
              </div>
            </aside>
          </div>
        </section>
      ) : null}

      <section className="stack">
        <div className="section-head">
          <h2>任务列表</h2>
          <span className="count">{tasks.length} 项</span>
        </div>
        {tasks.length === 0 ? (
          <EmptyState
            title="暂无分析任务"
            description="选择项目和分支后，开始第一次 MR 分析。"
            icon={<GitPullRequest size={22} strokeWidth={1.75} />}
          />
        ) : (
          <div className="mr-history">
            {tasks.map((task) => (
              <div
                key={task.id}
                className="mr-history-row"
                data-active={task.id === selectedId ? "" : undefined}
              >
                <button type="button" className="mr-history-main" onClick={() => select(task)}>
                  <span className="mr-history-branch">
                    {task.target_branch} <span className="muted">→</span> {task.base_branch}
                  </span>
                  <span className="mr-history-meta">
                    <span className="mr-project" title={task.repo_path}>
                      {projectName(task.repo_path)}
                    </span>
                    <StatusBadge status={task.status} />
                    <span className="muted">{formatTime(task.created_at)}</span>
                    {task.duration_ms > 0 ? <span className="muted">{formatDuration(task.duration_ms)}</span> : null}
                  </span>
                </button>
                <div className="mr-history-actions">
                  <Button size="sm" variant="ghost" onClick={() => openReport(task)}>
                    报告
                  </Button>
                  {task.worktree_path ? (
                    <Button
                      size="sm"
                      variant="ghost"
                      aria-label="打开工作区"
                      onClick={() => MR.openWorkspace(task.id).catch((e) => toast.show("error", errorMessage(e)))}
                    >
                      <FolderOpen size={14} />
                    </Button>
                  ) : null}
                  {isRunning(task) ? (
                    <Button size="sm" variant="ghost" aria-label="取消任务" onClick={() => cancel(task)}>
                      <Square size={14} />
                    </Button>
                  ) : (
                    <Button size="sm" variant="ghost" aria-label="删除任务" onClick={() => remove(task)}>
                      <Trash2 size={14} />
                    </Button>
                  )}
                </div>
              </div>
            ))}
          </div>
        )}
      </section>

      <Dialog open={projectsOpen} onOpenChange={setProjectsOpen}>
        <DialogContent
          className="mr-project-dialog"
          title="项目管理"
          description="保存常用代码库，开始分析时直接选择项目即可，无需每次手动选择目录。"
        >
          <div className="mr-project-manager">
            {projects.length === 0 ? (
              <p className="muted">还没有项目，请填写名称并选择代码库目录后添加。</p>
            ) : (
              <div className="mr-project-list">
                {projects.map((project) => (
                  <div
                    key={project.id}
                    className="mr-project-row"
                    data-active={project.id === editingProjectId ? "" : undefined}
                  >
                    <div className="mr-project-info">
                      <strong>{project.name}</strong>
                      <span className="muted" title={project.repo_path}>
                        {project.repo_path}
                      </span>
                    </div>
                    <div className="mr-history-actions">
                      <Button size="sm" variant="ghost" aria-label={`编辑项目 ${project.name}`} onClick={() => editProject(project)}>
                        <Pencil size={14} />
                      </Button>
                      <Button
                        size="sm"
                        variant="ghost"
                        aria-label={`删除项目 ${project.name}`}
                        onClick={() => removeProject(project)}
                      >
                        <Trash2 size={14} />
                      </Button>
                    </div>
                  </div>
                ))}
              </div>
            )}

            <div className="mr-project-form">
              <h3>{editingProjectId === null ? "新增项目" : "编辑项目"}</h3>
              <Input
                label="项目名称"
                value={projectNameInput}
                onChange={(event) => setProjectNameInput(event.currentTarget.value)}
                placeholder="例如：Nezha"
              />
              <div className="mr-repo-row">
                <Input
                  label="代码库目录"
                  value={projectPathInput}
                  onChange={(event) => setProjectPathInput(event.currentTarget.value)}
                  placeholder="/path/to/repo"
                />
                <Button variant="secondary" onClick={pickProjectPath}>
                  <FolderOpen size={16} />
                  选择目录
                </Button>
              </div>
              <div className="row row-end">
                {editingProjectId !== null ? (
                  <Button variant="ghost" onClick={resetProjectForm}>
                    取消编辑
                  </Button>
                ) : null}
                <Button loading={savingProject} onClick={saveProject}>
                  <Plus size={16} />
                  {editingProjectId === null ? "添加项目" : "保存修改"}
                </Button>
              </div>
            </div>
          </div>
        </DialogContent>
      </Dialog>
    </div>
  );
}

export default MrAnalysis;
