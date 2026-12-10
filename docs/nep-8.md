# NEP-8: MR 分析 — Design Spec

## Summary

新增「MR 分析」工具：用户选择本地代码库目录、目标分支与比对分支（默认 `master`）后，创建一个后台异步任务。任务会确认远程目标分支存在，建立独立的 git worktree，并在其中调用 `logoscode run` 对两个分支之间的 diff 做资深工程师视角的 code review，输出 Markdown 报告。任务进度实时推送到前端，任务信息、状态与报告持久化到 SQLite。

## 导航

工具导航栏固定 5 项（含「更多」），MR 分析位于第 2 位：

```
1 古文赏析   2 MR 分析   3 文件分享   4 二维码生成   5 更多…
```

## UI

```
┌─────────────────────────────────────────────────┐
│ 代码库目录: [/path/to/repo        ] [选择...]    │
│ 目标分支:   [feature/xxx                      ]  │
│ 比对分支:   [master                           ]  │
│                                  [ 开始分析 ]    │
└─────────────────────────────────────────────────┘

┌─ 当前任务 ───────────────────────────────────────┐
│ 状态徽章 · 阶段步骤条 · 计时 · [取消]            │
│ ███████████░░░░░░ 45%                            │
│ 最近活动: read src/app.go / git diff ...         │
│ 报告（流式呈现，完成后渲染 Markdown）            │
└─────────────────────────────────────────────────┘

┌─ 历史任务 ───────────────────────────────────────┐
│ feature/a → master  成功  3分12秒  12-10 18:00   │
│     点击查看完整报告 / 打开工作区 / 复制 / 删除  │
└─────────────────────────────────────────────────┘
```

- 任务按提交顺序排队（FIFO），同一时间只运行一个分析；进行中仍可提交新任务，排队中的任务可直接取消。
- 主页面只展示阶段、进度、变更统计与分析活动，不直接渲染报告正文。
- 历史任务与当前任务的「查看报告」会打开独立的报告页面（带返回按钮），展示完整报告、diff 统计与分析活动，并支持复制报告、打开工作区、取消与删除。
- 提交任务成功后清空输入框，比对分支恢复默认值 `master`。
- 报告使用现有 `renderMarkdown`（已做 HTML 净化）渲染。

## 后端结构

```
internal/mr/
  types.go    Task/Request、状态与阶段常量、校验
  git.go      git 命令封装：仓库解析、远程分支、fetch、worktree、diff
  store.go    SQLite 持久化（~/.x-nezha/db/mr.db）
  prompt.go   评审 prompt 构造（纯函数）
  review.go   调用 logoscode、解析 JSONL 事件、回调进度
internal/logoscode/   （从 internal/ai 抽取复用的 CLI 执行层）
service_mr.go          MR 服务 + 异步编排
```

`internal/ai/logoscode.go` 中已有成熟的 CLI 调用实现（解析 `--format json`、剔除 `NODE`/`NODE_OPTIONS`、识别错误事件），抽成 `internal/logoscode` 后由 `ai` 与 `mr` 共用。

### 任务状态机

```
pending → running → success | failed | canceled
```

阶段 `stage`：

```
validating → checking_remote → preparing_worktree → diffing → reviewing → done
```

`Task` 字段：`id, repo_path, target_branch, base_branch, status, stage, percent, message, diff_stat, report, error, worktree_path, log_lines, created_at, updated_at, finished_at, duration_ms`。

## Git / worktree 流程

所有命令使用 `exec.CommandContext` 直接传参（不经过 shell），并设置：

- `GIT_TERMINAL_PROMPT=0`，避免无凭据时挂起等待输入
- `--no-pager`、`-c core.quotepath=false`
- 网络类命令 2 分钟超时，评审 30 分钟超时

步骤：

1. `git -C <dir> rev-parse --show-toplevel` 解析真实仓库根；非 git 目录直接失败。
2. 解析远程：优先 `origin`，不存在则取第一个 remote；无 remote 报「仓库未配置远程仓库」。
3. `git ls-remote --heads <remote> <target>` 确认远程存在目标分支，不存在则明确报错。
4. `git fetch <remote> <target> <base>`；base 在远程不存在时回退本地 ref，仍不存在则报错并建议 `main`。
5. 创建 worktree：`git worktree add --detach ~/.x-nezha/mr/tasks/task-<id>/worktree <remote>/<target>`；`review.diff` 与 `report.md` 保存在同级的任务目录中
   - 使用 detached HEAD，避免目标分支已在主仓库检出时失败；
   - 目录在应用数据区，不污染用户仓库；删除任务时 `git worktree remove --force` + `prune`。
6. `git diff <remote>/<base>...HEAD`（三点，等价 MR 的 merge-base 语义）生成完整 patch 与 `--stat`。

超大 diff 处理：patch ≤ 2MB 时通过 `-f` 整体附给 logoscode；超过时附 `stat + 变更文件清单`，并在 prompt 中要求模型在 worktree 内按文件执行 `git diff` 查看细节。

## logoscode run 用法

实测确认的输出协议（`--format json`，逐行 JSON）：

- `text` / `text_start` / `text_delta` / `text` —— 报告正文增量，取 `delta`
- `tool_use` —— `part.type=tool`、`part.tool`（read/grep…）、`part.state.status/input/output`
- `step_start` / `step_finish` —— 含 token/cost
- `error` —— `error.data.message`；CLI 即使模型失败也可能以 0 退出，必须解析 error 事件

调用形态：

```
logoscode run --format json --dangerously-skip-permissions \
  --dir <worktree> --file=<review.diff> --title "MR 分析 #<id>" [-m <model>] -- <prompt>
```

- 必须加 `--dangerously-skip-permissions`，否则无头环境下工具调用会等待审批而卡死；
- 模型与额外参数复用「设置」中已有的 `AISettings.Logoscode`；
- 启动前剔除 `NODE`/`NODE_OPTIONS`（桌面 App 继承的 Node 会让 CLI 拒绝运行）。

### 评审 Prompt

报告要短、重点突出。要求输出纯 Markdown，只含：

1. 结论（可合入 / 需修改后合入 / 阻塞，理由不超过两句）
2. 影响面（模块、接口、数据、调用方；必须能在 diff 或已读文件中对应）
3. 风险等级：变更本身、实现方案各给 低/中/高，并各用一句写清依据
4. 问题与优化，按 `P0 阻塞 / P1 应当修复 / P2 有证据的改进` 分级；每条必须有 `文件:行号`、可核对的证据、基于证据的后果、可执行建议

约束：没有位置或证据的条目不写；禁止猜测和「可能/或许」；读不到的调用方与运行时行为直接省略。

## 实时更新与持久化

采用 mygo 事件而非 Channel：

```go
var mrProgress = mygo.NewEvent[MRTask]("mr:progress")
// 前端：events.mrProgress.on(task => ...)
```

理由：后台任务与页面订阅解耦，无订阅者时不阻塞；刷新/切页后重新订阅即可恢复。

- 每个阶段变化、tool 事件、报告增量（节流 1s）广播一次 `Task` 快照；
- 快照节流写库（阶段变化必写、正文 1s 一次）；
- 完成时写最终报告、`diff_stat`、耗时、worktree 路径；
- 启动时把遗留的 `pending/running` 行标记为 `failed: 应用退出导致任务中断`；
- 任务注册表 `map[int64]context.CancelFunc` 支持取消（杀进程 + 标记 canceled）。

数据库 `~/.x-nezha/db/mr.db`，表 `mr_tasks`（独立于 `fileshare.db`，不动现有数据）。

## 测试

- `internal/mr`：用临时 bare 仓库 + 本地 clone 测远程分支判断、worktree 创建、三点 diff、缺分支/无 remote 报错；store CRUD 与启动中断恢复；prompt 纯函数输出；`review` 用假 `logoscode` 脚本回放 JSONL，验证 delta 聚合、tool 事件、error 事件与进度回调。
- 前端：`bun run typecheck`。
- 手工验收：临时仓库造 feature 分支 → 发起分析 → 观察实时进度与报告 → 重启 App 确认历史与报告仍在 → 删除任务确认 worktree 清理。
