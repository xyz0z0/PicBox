# 用 Orca 调度 `pi` 子 Agent

本文件是 [`AGENTS.md`](../AGENTS.md#子任务委派)「子任务委派」一章的操作步骤：把一件事交给 `pi`
worker 跑、等它回报、核对回执与产物、按当前版本规则收尾。委派与并行原则见 `AGENTS.md`；
这里写的是**怎么一步步做，以及哪一步在没有证据时不许往下走**。

文中的 `ORCA` 指**本次会话解析出来的那一个可执行文件**（见 §1）。换机器、换会话都要重新解析，
不能照抄名字。

> **版本基准**：本文件按本机 `ORCA skills get orchestration` 的说明改写（撰写时对应 Orca `1.4.284`）。
> 当前版本由 `worker-start` 自动识别调用者并绑定 Run / Task / Dispatch，worker 完成后自动关闭
> 并把结果送达协调者，因此**不强制 `run-create`，不轮询 `check`，也不手工 `worker-release`**。
> 这些命令在本文件中只作为「旧版机制」说明出现。换版本后先重读指南，以版本匹配的说明为准。

## 0. 适用前提

Orca 的调度是**有状态的协调层**：Task 表示任务，Dispatch 表示一次尝试，重试会产生新的 Dispatch。
生命周期权威只来自活跃的 Dispatch，不来自终端标题、旧数据库行、聊天记录或「看起来像」的 pane。
因此所有「已完成 / 已释放 / 成功」的结论都必须有回执支撑，否则一律记为**未知**。

不能用别的子 agent 工具（本地 subagent、同步 API 调用）冒充 Orca 调度：那样没有 Run、Task、
Dispatch 的来源记录（provenance），事后无法审计谁做完了什么。

## 1. 先选 CLI，然后全程只用它

按顺序判断，**只选一次**，之后每条命令都用它：

| 顺序 | 条件 | 用哪个 |
| :--- | :--- | :--- |
| 1 | 环境变量 `ORCA_CLI_COMMAND` 有值 | 用它（Orca 给受管会话导出的） |
| 2 | 会话暴露 `ORCA_DEV_REPO_ROOT`（dev checkout） | `orca-dev` |
| 3 | Linux 上、不在 Orca 受管终端里 | `orca-ide` |
| 4 | 以上都不成立 | `orca` |

Linux 非受管环境**不要直接运行裸 `orca`**：它通常解析到 GNOME 的**屏幕阅读器** `orca`。
可先只读检查解析结果，再选定一个：

```sh
printf '%s\n' "$ORCA_CLI_COMMAND"; command -v orca-ide orca-dev orca
```

选定后用 `ORCA --version` 记下版本，并按 §2 读与该版本匹配的指南；解析结果与 `skills get` 的
输出不对应时以指南为准。

选定的可执行文件跑不起来时，**报出它的原始错误并停下**，不要换下一个。

## 2. 读版本匹配的调度说明

```sh
ORCA skills get orchestration                # 精简版主循环，先读这个
ORCA skills get orchestration --references   # 列出条件参考文档的名字
```

只有命中动作门（placement、恢复与清理、消息与门禁、DAG 扩写）时，才按门禁点名的文件单独取：

```sh
ORCA skills get orchestration --reference references/recovery-and-cleanup.md
```

`--reference` 被拒时改用 `--full` 通读一次，只读其中被点名的**那一份**。若 `skills get` 不存在，
只用 `--help` 做只读发现，**不要猜命令和参数**。

`orca-cli` 与 `orchestration` 是两个 skill：前者管 worktree / 终端 / 浏览器，后者管 Run / Task /
Dispatch / `ask` / `worker_*`。要「监督、等待、协调」时用后者。

## 3. 确认运行时状态，排除沙箱误报

```sh
ORCA status --json
```

健康状态为 `result.runtime.state == "ready"`、`reachable == true`、`connectionState == "connected"`。
受限沙箱内可能误报 `stale_bootstrap` / `not_running`：

1. 先在**沙箱外**（提权 / 宿主机终端）重跑同一条 `status --json`；
2. 沙箱外是 `ready`，后续 Orca 命令使用已验证可连接的执行环境，并保留两次状态作诊断证据；
3. 若报 `runtime_access_denied`，按权限流程重跑，不要启动或重启 Orca；
4. 若沙箱外也明确报告未运行，按版本匹配指南执行 `ORCA open --json` 后复查。

**不要**因为一次 `stale_bootstrap` 就重启 Orca 或起新 app，以免打断正在运行的其他 pane。

## 4. handle 只在需要它的命令上核对

`worker-start` 会自己识别调用者，**当前版本的常规派发不需要 `--from` / `--terminal`**，也不必先做
身份核对。只有确实要传 handle 的命令（例如 `check --terminal`、`send --from`、`ask --from`、
`worker_done --from`）才需要可信的运行时 handle（`term_<uuid>`），核对规则是：

- 有 sender / 注入前导（preamble）时：原样使用前导里的 handle，一个字都不改。
- 没有前导时：执行 `ORCA terminal list --json`，用**本会话自己的实时输出**核对：`worktreePath`
  指向当前工作目录、`title` / `agentIdentity` 与当前 agent 一致、`lastOutputAt` 随刚才的命令更新。
- `ORCA_TERMINAL_HANDLE` 可作交叉验证，但仍须与实时证据一致。

**绝不能凭标题冒用别的 pane**；无法确认身份时立即停止并向用户报告阻塞。

## 5. 当前版本的主流程（可执行）

> 示例中用 `ORCA` 代表 §1 解析出的可执行文件；`<spec-file>` 是用文件工具写好的自包含 spec
> （见 §6）。**不要用 heredoc/here-string 传 spec**，它们可能把 shell 挂住。

```sh
# 0) 最小能力探测：确认这台机器上的 Orca 认得 pi（不在列表里才回退宿主内置 agent）
ORCA agent installed --environment local --worktree current --json

# 1) 起一个 pi worker，落在当前仓库；--environment local 固定在本机 Orca
ORCA orchestration worker-start --environment local \
  --spec-file <spec-file> --worktree current --agent pi --json

# 2) 记下回执里的 runId / taskId / dispatchId（§7），然后结束本轮
#    “报告结果”“做完告诉我”也仍然是结束本轮：Orca 会唤醒你，不要 sleep/poll。

# 3) 被唤醒时按唤醒信息执行它给出的命令（那才是权威形式），一次即可
ORCA orchestration check --terminal <your_handle> --json
#    需要指定类型时：--types "worker_done,escalation,question"

# 4) 反馈或补充要求（任何状态都可用；已结束的 worker 会收到 follow-up Task）
ORCA orchestration send --to dispatch:<dispatch_id> --subject "<主题>" --body-file <body-file>

# 5) 需要看 worker 最近输出时读它，不要进它终端里输命令
ORCA orchestration worker-read --dispatch <dispatch_id> --json
```

要点：

- `--environment local` 让命令落在本机 Orca，无视 shell 里的 `ORCA_ENVIRONMENT` / pairing code；
  需要落在配对的远端时才改用 `--on <server>`（先读 `references/placement-and-remote.md`）。
- `--worktree current` 使用当前工作区（本仓库），因此 worker 直接改的就是这份检出，
  `frontend/dist/` 的新鲜度按 `CODE-STANDARDS.md` 逐字节核对。
- `--model` / `--effort` 只在用户点名时传；`pi` 的默认模型与推理配置保持默认。
- `--keep-open` 只在**用户要继续使用这个 worker 对话**时加；否则让它按默认自动关闭。
- 不要手工创建 checkout：worker 的工作区由 `worker-start` 创建。
- **不调用** `run-create`：当前版本自动绑定 Run。只有在需要显式给一批 Task 编目、且确实要一个
  具名 Run 时，才对同一 Orca 执行 `ORCA orchestration run-create --environment local --objective "<一句话目标>" --json`，
  这不是派发的前置步骤。
- **不调用** `worker-release` 做常规收尾，也不轮询 `check`：worker 完成会自动结算与关闭，
  其完成消息会唤醒协调者；`worker-release` 只是旧版或显式回收时的清理动作（§11）。

## 6. Task spec 必须自包含

不要假定 worker 能看到主会话历史。`--spec-file` 的内容包含以下五段，外加本仓库的固定边界：

- **Target**：要动的文件 / 组件 / 环境（给完整路径，例如 `internal/server/config.go`、
  `frontend/src/pages/admin-page.tsx`、`docs/development-contracts.md`）。
- **Change**：要产出的具体结果（改什么、写成什么样、需要哪些证据）。
- **Constraints** 指明允许修改的文件和需要保持的行为。按 `AGENTS.md` 约定，worker 不提交、推送、发布或部署。
  涉及 Web UI 验收时使用隔离临时实例与独立浏览器环境。涉及前端源码时按 `CODE-STANDARDS.md` 重建
  `frontend/dist/`，把它随源码一起回交。
- **Ownership**：本 worker 的角色（实施 / 独立复核 / 验收）与写入范围；只读角色禁止改代码。
- **Observable acceptance**：用哪条命令或哪份证据证明做完了。按改动类型写，例如纯文档
  「`git diff --check` + 相对链接与占位符校验通过」，Go「`go vet ./...` 与
  `go test -race ./... -timeout 450s` 通过」，前端「`pnpm verify` 通过且 `frontend/dist/` 已重建」。
- **输出格式与停止条件**：要回报的文件清单、命令与结果、未完成项、阻塞；单问题最多 2 次尝试，
  需要外部输入时立即 escalate。

用户在本次会话里指定了机器（包括「就这台」）时，spec 末尾追加一行：

```text
Placement: <machine name> (<kind> <id>), <reason>.
```

本机写作 `this machine (local)`；理由是「用户点名」。

### 角色与默认流程

- **实施 worker**：按 spec 修改代码/文档、补回归用例、运行与改动相关的测试，交付改动文件、
  行为变化、测试命令与结果、未完成项和阻塞。
- **独立复核 worker**（只读）：检查需求覆盖、风险与遗漏，反馈具体问题，不代改代码；
  实施者自查不代替独立复核。
- **验收 worker**（只读）：在集成后的最终产物上按 spec 条件运行必要检查及跨模块验证，
  提供可回查证据（命令、输出、diff、产物路径）。

简单任务可合并复核与验收；复杂或高风险任务按风险拆开。三个角色默认由 `pi` 承担，`pi` 不可用时
按 `AGENTS.md` 回退宿主内置子 agent；派不出独立 worker 时由主 agent 承担并明确说明。

**反馈与继续派发**：问题汇总后用 `send --to dispatch:<dispatch_id>` 交回实施方；`--retry-of`
只用于确认 `failed` / `stopped` 的尝试，不要拿来盲重发。

### 拆分与并行

- **按可独立验收的行为拆分**，不机械按文件切碎，也不把弱关联问题塞进同一个 worker。
- **先明确接口和依赖，再启动**；无依赖且写入隔离的任务并行推进（通常先开 2–3 个 worker，
  当前版本建议一次不超过约 4 个）。写入重叠时用隔离 worktree 或串行化。
- **同时启动**：多个独立 worker 放在同一条 shell 命令里一起启动，然后结束本轮，让 Orca 唤醒
  （并行启动的写法见 `references/parallel-start.md`）。
- **委派收益要覆盖协调成本**：过小任务主 agent 可直接完成并简要说明。

### 验收与避免重复工作

- **worker 默认不提交、不发布、不自行重复全量检查**。本地提交按 `AGENTS.md` 的 Stage 3 执行。
- **检查按条件只跑一次**：验收在集成产物上统一运行一次该改动类型要求的检查（纯文档按 spec
  条件只做 diff、链接与占位符校验），主 agent 核对证据，仅在后续相关改动、失败或仍有未解决风险时补跑。
- **接手必须交接写入权**：主 agent 接手前须确认 worker 已停止写入，记录已有产物与剩余工作，
  避免双方并发修改同一范围。

## 7. 保存回执里的三个 ID

立刻抄下并全程复用（**不许重构、缩写或猜测**）：

- `runId`（`worker-start` 返回的 `result.runId`）
- `dispatchId`（`ctx_...`）
- `taskId`（`task_...`）

回执丢失时用 `worker-list --run <run_id> --json`、`worker-show --dispatch <id> --json` 或
`request-show --request <request_id> --json` 查回。

## 8. 等待与唤醒

- **不轮询、不写 watch/轮询脚本、不 sleep 循环**：普通 `check` 会把邮件取走并对你隐藏，
  轮询会让该来的唤醒到不了你。发完 `worker-start` 就结束本轮，由 Orca 唤醒。
- 被唤醒时若消息里给了 `check` 命令，就执行它（一次）；返回的是整批 FIFO 消息，逐条处理完再
  按提示 `--ack <delivery_id>`（新版本已自动标记，`--ack` 只用于旧版批次）。
- 一次超时 / 空结果 / 连接中断 → 记为**检查点或未知**，不是失败，**不重启、不重发、不释放**。
- `unverifiable` 的存活状态**什么都不授权**：既不能认定进程已死，也不能据此重试。
- `--types` 只决定何时唤醒，不改变返回内容。

## 9. 成功必须核对两样东西

1. **回执 ID 对得上**：`worker_done` 里的 `taskId` / `dispatchId` 与 §7 记录一致。
2. **产物真的在**：`--outcome succeeded` 且修改文件/报告确实存在、符合 spec 边界
   （用 `git status --porcelain --untracked-files=all` 与 `git diff --check` 核对，确认没有越界
   改动、没有带进 `data/`、密钥或 `/tmp` 报告）。

同时须响应 `question`（`ORCA orchestration reply --id <message_id> --body "<答案>" --json`）与
`escalation`，不回复直接结算等于丢弃问题。worker 报出的失败或测试红不能标成完成。

## 10. 失败与恢复（禁止盲重发）

| 观察到的 | 该怎么办 |
| :--- | :--- |
| 一次 `check` 超时 / 空 | 记为检查点，等下一次唤醒（§8），不重启、不重发 |
| 连接中断 / 远端无响应 | 记为 `unverifiable`，保留现状；**不能**认定进程已死 |
| `worker-start` 非零退出 | **不要重发**：读回执的 `failedStage` / `residualResources`，再读 `references/recovery-and-cleanup.md` 按点名步骤处理；`send` / `worker-start` 失败时只做 CLI 打印的恢复动作，不改文件、不换 ID 重试 |
| `escalation` 且 `stopReason=lost` | 先 `worker-show --dispatch <id>`：原 agent 可能仍在跑；`unverifiable` 不授权发信或重试，如实报告不确定性 |
| `escalation` 且 `stopReason=exited` | 进程退出已确认：必要时停止，然后可以重试或报告用户 |
| 正面证明 `failed` / `stopped` | 用同一 `--task <id>` + `--retry-of <dispatch_id>` 重试，placement 显式重写 |
| 变更回执丢失 | `request-show --request <request_id> --json` 查证后再决定 |
| 需要等休眠中的 provider 配额或外部输入 | 用 `ask` 问协调者或报告阻塞，不要自己重发 |

## 11. 收尾与清理

- 当前版本里 worker 完成会**自动结算并关闭**，还会关掉它自己开的 setup 终端与标签页；
  因此常规收尾**不需要** `worker-release`，也不要为了「看起来干净」去关终端。
- 收尾时按需核对一次资源账目：`ORCA orchestration worker-list --run <run_id> --json`；
  若某个 worker 的 `next` 字段有值，**按它给的下一步做**。`worker-list` 的
  `terminal-state` 只是进程账目，和 Task 状态是两回事；带 `autoReleaseAt` 的 `reclaimable`
  worker 会在该时间自动释放。
- 用户要继续用某个 worker 对话时，用 `--keep-open` 启动或 `worker-keep-open --dispatch <id>`；
  这类 worker 会留给用户，不要关。
- 需要显式停止或回收时（用户取消、分配被放弃）才读 `references/recovery-and-cleanup.md`：
  请求 guarded stop / fencing **不等于**已确认 agent 停止，必须读回执；返回 `retained`
  （如 `user_takeover`）就如实报告，不强行关终端。
- 结束本任务时给协调者发**恰好一次** `worker_done`，正文写清做了什么、发现了什么、还剩什么；
  不改 `--task-id` / `--dispatch-id`，并按 CLI 打印的恢复提示处理失败。

## 12. 与 PicBox 验证矩阵的衔接

- worker 只跑与本次改动相关的检查；主 agent 在 Stage 2 于集成产物上统一跑一次矩阵要求的检查
  （见 `AGENTS.md`「验证边界」），不重复跑未变化代码上已通过的检查。
- 会起服务或等浏览器的命令（`node scripts/test-web-v2.cjs`、截图）必须设超时；失败先核查
  进程/端口状态，不擅自停止用户服务。浏览器验收用隔离临时实例 + 独立浏览器环境，
  CSS/交互证据与 HTTP 断言分别记录，未经用户明确授权不操作其浏览器。
- 发布与部署不在 worker 默认范围内：`./scripts/build-release.sh` 与 `deploy/INSTALL.md` 的步骤
  只在用户明确要求时由主 agent 执行。
