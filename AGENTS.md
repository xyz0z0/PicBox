<!-- rules-source: agent-rules-kit@v1.1.0 | preset: multi-agent-standard | modules: delegation-core, delegation-orca-pi, worker-discipline, delivery-three-stage, lessons-and-contracts, commit-and-release -->
# Repository Guidelines

PicBox 是自托管的图片服务：Go 单二进制提供 HTTP 与 API，界面是嵌入二进制的静态 React 包。
本文件写给在本仓库里改代码的人（含 agent）。改动前先读 [`CODE-STANDARDS.md`](./CODE-STANDARDS.md)；
动代码时还要读 [`LESSONS.md`](./LESSONS.md) 与 [`docs/development-contracts.md`](docs/development-contracts.md)。

## 子任务委派

- **先识别主任务**：按用户要验收的结果划定范围。范围与验收标准明确时优先把主任务交给子 agent；只派搭建、样本或清理、核心活仍由主 agent 干，不算完成委派。零碎操作直接处理。
- **默认路线**：优先用 Orca 调度 `pi`（模型与推理保持默认，用户点名才传 `--model` / `--effort`）。派发前按 [`docs/orchestration.md`](docs/orchestration.md) 做最小能力探测；子 agent 能否使用所需工具或权限不明确时先让它最小探测，确认受限后由主 agent 只接手受限步骤，并在交付里说明具体原因。Orca 或 `pi` 真不可用才回退宿主内置子 agent（Codex `spawn_agent`、Antigravity `invoke_subagent` / `run_workflow`），并报告失败的命令与原因；两者都不可用或委派成本高于收益时由主 agent 直接完成并说明。
- **Codex 主会话**：单一模型，除极零碎操作外优先经 Orca 派 `pi` 分担检索、实施、复核与验收以节省 token。
- **Antigravity（`agy`，Orchestrator）**：单模块中小改动可自行完成；多模块并行、隔离 worktree、长构建/测试、配额转移与 Stage 1 独立复核仍走 Orca（换模型不换上下文，不能替代全新上下文的复核）；无 Orca 或纯只读扇出时用 `invoke_subagent` / `run_workflow`。
- **角色**：实施（改代码/文档、补回归、跑相关检查、回报证据与阻塞；自查不代替复核）、独立复核（只读，报问题不改代码）、验收（在集成产物上跑必要检查、给可回查证据）、主 agent（澄清、拆分、决策、定向复核并对交付负责；不预先做完 worker 的检索，不重复已通过的检查）。简单任务可合并复核与验收。
- **会话**：独立新任务新建 worker；同一任务的补充/修复优先复用原 worker（已结束时用 `send --to dispatch:<id>` 开 follow-up）。只清理本任务创建的会话，不动用户其他会话、不切用户 cwd、不停止或重启 Orca core/server。worker 默认不再向下派发，需要额外人力时 escalate。
- **连续流程归同一个 worker**：依赖同一浏览器标签页、登录状态或临时实例的连续流程交给同一个子 agent 从头做到尾；互不依赖的任务按容量并行。
- **拆分**：按可独立验收的行为拆（诊断 / 最小修复 / 定向验证 / 构建交付分开），不要让多个 worker 同时改同一文件（重叠写入须隔离 worktree 或串行）。spec 自包含：目标、上下文、文件入口与检索边界、允许修改范围、验收标准、超时、输出格式与停止条件；长报告写文件回报路径。
- **反馈与重验**：复核或验收发现的问题由主 agent 汇总交回实施方，按影响范围重验，仅在相关改动、失败或仍有未解决风险时补跑检查。

Orca 的命令步骤见 [`docs/orchestration.md`](docs/orchestration.md)：CLI 解析、版本匹配指南、`worker-start --environment local --worktree current --agent pi`、回执与产物核对、失败恢复和收尾。当前版本自动绑定与关闭 worker，不强制 `run-create`、不轮询、不手工 `worker-release`。

### 三阶段交付流程

每次开发/修复任务交付前按顺序收口（纯调研/分析不触发）：

- **豁免边界**：纯文档改动只做 `git diff --check`、相对链接（含锚点）与占位符校验；改 `LESSONS.md` 另按人工格式门禁核对；改 `.env.example` 跑下方「配置模板」的定向测试。

1. **Stage 1 静态复核**：纯文档/文案/注释微调由主 agent 复核 diff 与链接；涉及行为、跨模块、前端或 Go 代码的改动派独立只读复核 worker（优先 `pi`）。对照需求、`CODE-STANDARDS.md` 与行为契约查入口、失败/取消路径、回滚、回归与越界改动；不在这里跑编译或全量测试。
2. **Stage 2 验收**：在集成后的最终产物上按下方「验证边界」矩阵跑该改动类型要求的检查，不重抄矩阵内容；分别记录自动测试、隔离实例与目视验收的实际结果，跳过项单列。
3. **Stage 3 提交**：Stage 1/2 通过并**回交集中复核通过后**才考虑本地 `git commit`；只有本轮明确需要提交时才提交，worker 不提交。未获明确指示不 commit、不 push、不打 tag、不发布、不部署。

**熔断（最多 3 轮）**：Stage 1/2 未通过由主 agent 汇总交回实施方修复并重验（汇总 → 修复 → 重验为一轮）。超过 3 轮或必需检查受环境阻塞无法继续时立即停止，不进入 Stage 3，报告失败点、已尝试修复与当前状态。

## 检索边界、最小改动与重试上限

### 1. 检索范围

- **直接读已知路径**：用户或主 agent 给出完整文件路径时直接读取，仅沿已知文件的直接引用读取必要依赖。
- **限定搜索根**：需要搜索时检索根严格限于当前工程目录；作为 worker 时遵守派发指定的更窄范围。**禁止以 `/` 或系统目录为根搜索，不使用 `locate`**（仅用户明确要求全盘查找时才执行，且必须加 `timeout` 并排除 `/proc`、`/sys`、`/dev`）。
- **先看顶层再定向搜**：工程树较大时先 `ls` 顶层，再用 `rg` / `git ls-files` / `fd` 定向检索，排除 `frontend/node_modules/`、`frontend/dist/`（产物守卫需要时除外）、`.git/`、`dist/`、`data/`。
- **不重复检索**：不重复检索已取得的证据；派发子任务时传递检索边界和已知路径。

### 2. 最小改动原则

- 只做解决所述问题必需的最小改动，不顺带重构、不增加无关防御逻辑、不改变既有业务行为。
- 发现范围外的其他风险单独说明；必须扩大范围才能解决时，先说明原因并取得同意。

### 3. 目标缺失与阻塞回报

- 在允许范围内找不到目标时，暂停依赖该目标的步骤，继续可独立完成的工作；**不扩大检索范围、不猜路径、不反复试探**。
- 一次性列清缺失信息（完整路径、模块名、类名或外部条件等）：独立运行时向用户提问，作为 worker 时通过派发通道向主 agent 报告。

### 4. 重试上限（最多 2 次）与命令超时

- **单问题最多 2 次尝试（含首次）**：重跑同一失败命令也计为一次尝试；仅查看日志或分析已有输出属于诊断。确认需要外部输入时立即报告阻塞。
- **禁止无效空转**：禁止为了等间歇性失败“再跑一遍看看”而连续重跑测试；禁止反复重装/重启模拟器或设备；禁止对同一处代码连续打补丁试错。
- **区分产品缺陷与测试基础设施问题**：证据不足时报告“原因未确认”并附观察结果；确认为测试基础设施问题且在任务范围内时最多修 1 轮（计入上述上限），仍不稳定则报告阻塞。
- **命令超时保护**：GUI、截图、网络探针、`node scripts/test-web-v2.cjs` 这类会起服务或等浏览器的命令必须设置超时；超时不等于完成、失败或允许杀进程，失败后先核查目标进程/端口/实例状态，不得擅自停止用户应用或系统服务。
- **诚实结论**：明确列清哪些验证已通过、哪些未确认或跳过，**不得用“应该没问题”代替未验证项**。

## 改代码前先读错题本与行为契约

修改代码前先通读 [`LESSONS.md`](LESSONS.md) 与 [`docs/development-contracts.md`](docs/development-contracts.md)：

- **`LESSONS.md`**：记录开发 PicBox 自身时反复踩到的错误模式，每条必须包含 `Why`、`How to apply`、`Evidence`（绝对日期 `YYYY-MM-DD` + 可回查的 commit hash / issue 编号）和 `Seen` 计数；没有证据的条目删掉，不补写猜测的历史。
- **升级规则**：同一条错误在**三个不同日期**重复出现后升级为 [`docs/development-contracts.md`](docs/development-contracts.md) 中的无条件契约（配回归测试兜底），`LESSONS.md` 只留指针，不在两处维护同一事实。
- **格式门禁**：本仓库未接入 `tools/dev_lessons.py`，由改动者与 review 人工核对必填字段、绝对日期与证据锚点；缺字段、无证据锚点或用“上周/最近”等相对时间的条目不算有效记录。
- **行为变更流程**：涉及外部查询、缓存或持久化的行为改动，按 [`docs/development-contracts.md`](docs/development-contracts.md#behavior-change-workflow) 的 `Behavior change workflow` 设计与验收，并遵守下方 schema 规则。

## 目录与所有权

| 路径 | 说明 |
| --- | --- |
| `cmd/picbox/` | 入口：`--version`、配置加载、HTTP 服务生命周期与优雅退出 |
| `internal/server/` | 路由、认证、图片、管理端、SQLite schema/open 校验、邮件、审计、限流 |
| `frontend/app/`、`frontend/lib/` | 从 PicHome 复制过来的纯浏览器组件与函数（原样复用，不要重写成简化界面） |
| `frontend/src/` | 静态入口、页面装配（`main.tsx`、`src/pages/*`）、shims、jsdom 行为测试 |
| `frontend/dist/` | Vite 构建产物，**必须提交**（Go 二进制嵌入它） |
| `deploy/` | systemd 模板与安装/升级/回滚说明 |
| `scripts/` | 发布打包、打包守卫、HTTP 回归、Docker 资源验收 |
| `testdata/` | 资源验收原始记录（来源阶段，见 `VALIDATION.md`） |
| `docs/` | 调度手册（`orchestration.md`）与行为契约（`development-contracts.md`） |

Go module 名为 `picbox`。命令、二进制、systemd unit、配置前缀统一为 `picbox` / `PICBOX_`；
通用变量（`BASEURL`、`SMTP_*`、`UPLOAD_MAX_BYTES`、`TRUSTED_PROXIES` 等）保持既有语义。

## 命令

```sh
# 前端（pnpm 10，与 CI 一致）
(cd frontend && npx -y pnpm@10 install --frozen-lockfile)
(cd frontend && npx -y pnpm@10 verify)  # tsc + jsdom 行为测试 + vite build + check-dist

# Go
go mod verify
go vet ./...
go test -race ./... -timeout 450s

# 配置模板定向校验（改了 .env.example 或配置解析时）
go test ./internal/server -run 'TestLoadConfig|TestNormalizeConfig|TestIllegalEnvironmentValues'

# 打包与回归（都在仓库根执行）
./scripts/test-build-release.sh
./scripts/build-release.sh --version 0.0.1-dev.1
node scripts/test-web-v2.cjs                       # 自己临时构建并启动隔离服务
PICBOX_BIN=/path/to/picbox node scripts/test-web-v2.cjs
```

`go test -race ./...` 需要约 3 分钟（真实 SQLite 与图片处理），不要用 `-short` 或缩小范围冒充全量。

## 验证边界

| 改动 | 必须做 |
| --- | --- |
| 纯文档（只改 `*.md`） | `git diff --check`；核对新增/修改的相对链接（含分节锚点）目标存在；无未填的规则母库占位符；无尾随空白 |
| `LESSONS.md`、`docs/development-contracts.md` | 同纯文档，并按人工格式门禁核对必填字段与证据锚点，不伪造历史证据 |
| 配置模板 `.env.example` | `go test ./internal/server -run 'TestLoadConfig|TestNormalizeConfig|TestIllegalEnvironmentValues'`（覆盖配置解析与启动前拒绝非法值），并核对模板键与 README、部署说明一致 |
| Go 代码 | `go vet ./...`、`go test -race ./... -timeout 450s`，涉及发布脚本时再跑 `./scripts/test-build-release.sh` |
| 前端源码（`frontend/app`、`frontend/lib`、`frontend/src`、`package.json`） | `pnpm verify`，提交重建的 `frontend/dist/`（逐字节一致） |
| 打包/清理/写入类脚本 | `bash -n <script>` + 对应守卫脚本（`test-build-release.sh`） |
| HTTP 契约或静态壳 | `node scripts/test-web-v2.cjs`（196 条断言） |
| Web UI 目视验收 | 隔离临时实例 + 独立浏览器环境；CSS/交互证据与 HTTP 断言分别记录；不碰用户正在运行的实例或浏览器，未经明确授权不操作其浏览器 |
| 安装/升级文档（`deploy/INSTALL.md`、`deploy/picbox.service` 说明） | 命令与路径同 `scripts/build-release.sh`、`deploy/picbox.service` 实际产物一致 |

前端 `dist/` 新鲜度由 CI 的 git 状态比对守卫，脚本写入边界由 `test-build-release.sh` 守卫；
不要绕过它们，也不要删除断言来让测试变绿。

## 数据、密钥与产物

- 不要提交：`data/`、`*.sqlite*`、`auth.key`、上传的图片、真实 `.env`、`node_modules/`、
  `dist/release/`（发布包）、`resource-results*.json`。
- `.env.example` 必须保持可公开（不含真实密钥）；新增配置项同时更新 `.env.example` 与 README、
  `deploy/INSTALL.md` 中对应的说明（文档结构变了就按实际结构调整，不要新增不存在的表格）。
- 数据库 schema 变更必须走 `internal/server/schema.sql` 并同步 `schemaVersion`，
  且保持「非空数据库先只读校验标记」的顺序；不要用 `CREATE IF NOT EXISTS` 接管外部库。
- 不把 `/tmp` 报告、凭据、私有审计或测试数据带进仓库。

## 提交与发布规范

- **Commit 标题**：用中文，聚焦单一意图；需要归类时用 `area: 摘要`（例如 `docs: 初始化项目规范`）。
- **Commit 正文**：写清跑了哪些命令、结果如何、**没有尝试**什么，并引用适用的
  `CODE-STANDARDS.md` 规则（没有则写「无相关规则」）。
- **先回交、集中复核通过后再 commit**；**未经明确指示不得 push、发布或部署**。
- **同步文档与配置**：修改配置项时同步 `.env.example` 与使用说明（README / `deploy/INSTALL.md`）；
  修改对外接口或数据结构时同步相关文档与回归测试；修改持久化 schema 时兼顾历史数据兼容与迁移测试。
- **交付边界**：CI 在完整验证后打包，合法版本 tag 才发布 GitHub Release；本地不自动 push、不打 tag、
  不部署。本地手工出包或安装步骤见 [`deploy/INSTALL.md`](deploy/INSTALL.md)，只有用户明确要求时才执行。
- 部署服务时，未经用户明确授权不得操作其浏览器。

## 规则来源

本仓库规则由本机 `agent-rules-kit`（`/home/bob/vibe-code/agent-rules-kit`，`v1.1.0`）的
`multi-agent-standard` 套餐装配：模块 `delegation-core`、`delegation-orca-pi`、`worker-discipline`、
`delivery-three-stage`、`lessons-and-contracts`、`commit-and-release`；Orca 操作细节以本机
`orca skills get orchestration` 的版本匹配指南为准（见 [`docs/orchestration.md`](docs/orchestration.md)）。
项目专属内容（目录与所有权、命令、验证边界、数据与密钥、PicBox 的构建与发布约束）为本地规则，
升级母库时不得覆盖。

本文件只收录可自动化或可回查的条目。PicHome（源提交 `9a920c9`）的 `LESSONS.md` 记录了拆分前的
历史教训，其中与本仓库相关的两条已提升为 [`CODE-STANDARDS.md`](./CODE-STANDARDS.md)；其余条目绑定
源仓库的提交与脚本，未迁入以避免引用本仓库不存在的路径。
