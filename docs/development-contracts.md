# Development Contracts

本文件记录代码与回归测试当前保护的 PicBox 核心行为契约。修改实现时请将其作为硬约束遵守；
链接指向对应的回归测试或守卫脚本，用于导航而非替代测试。

当 [`LESSONS.md`](../LESSONS.md) 中的同一条错误在三个不同日期反复出现后，应升级到这里成为无条件
契约（去掉日期），并在 `LESSONS.md` 中只保留指针。`CODE-STANDARDS.md` 中的强制规范不再重复抄写，
这里只写「契约是什么 + 由谁兜底」。

## Behavior change workflow

涉及外部查询、缓存或持久化的行为改动，设计和验收阶段遵循以下流程：

1. **编码前列出真实输入状态与预期结果**：写明会影响行为的状态（例如缺失、部分可用、过期、
   历史持久化数据、schema 版本不匹配）以及每种状态下用户可见的结果，基于真实数据流而非机械穷举。
2. **围绕用户可见的业务结果编写测试**：断言用户能观察到的页面、返回值或持久化记录，
   而不仅仅断言某个内部辅助函数返回成功。
3. **按风险覆盖关键多步路径**：必要时覆盖「首次部分失败 → 恢复 → 重试 → 读取结果」等状态转换，
   按实际风险挑选场景。
4. **同步文档与产物**：改动涉及 schema 时同步 `internal/server/schema.sql` 与 `schemaVersion`；
   涉及前端源码时重建 `frontend/dist/`；涉及配置项时同步 `.env.example` 与使用说明。

## 核心契约

<!-- 契约按「行为 + 兜底证据」成对记录；规则细节以 CODE-STANDARDS.md 与对应测试为准 -->

- **内嵌前端产物必须与源码逐字节一致**：`frontend/app`、`frontend/lib`、`frontend/src` 或
  `frontend/package.json` 的改动必须重建并提交 `frontend/dist/`。强制规范见
  [`CODE-STANDARDS.md`](../CODE-STANDARDS.md#内嵌前端产物必须与源码逐字节一致)；兜底为
  [`frontend/scripts/check-dist.mjs`](../frontend/scripts/check-dist.mjs)、
  [`frontend/src/tests/`](../frontend/src/tests) 的 jsdom 行为测试与 CI 的 dist 新鲜度检查。

- **只接受本仓库创建的数据库**：非空数据库在打开时先做只读校验，只接受带本仓库
  `picbox_meta` 标记且 `schema_version` 匹配的库；外部库（如 Prisma 生成）与旧版本库在任一改写型
  PRAGMA 之前被拒绝，不做就地迁移。实现与回归见
  [`internal/server/db.go`](../internal/server/db.go)、[`internal/server/schema.sql`](../internal/server/schema.sql)、
  [`internal/server/db_test.go`](../internal/server/db_test.go)。

- **非法配置必须在启动前失败且不落盘**：环境变量非法值、密钥过短等情况在创建数据目录或密钥文件
  之前就报错退出。回归见 [`internal/server/config_test.go`](../internal/server/config_test.go)
  （`TestIllegalEnvironmentValuesFailStartup`、`TestShortJWTSecretFailsBeforeCreatingFiles`）。

- **认证状态与隐藏图片的访问控制**：强制改密、会话失效（`sessionVersion`）与隐藏图片的可访问性
  由服务端判定，前端不得自行放行。回归见
  [`internal/server/auth_change_password_test.go`](../internal/server/auth_change_password_test.go)、
  [`internal/server/admin_images_test.go`](../internal/server/admin_images_test.go) 与
  [`frontend/src/tests/dashboard-behavior.test.tsx`](../frontend/src/tests/dashboard-behavior.test.tsx)。

- **HTTP 契约与静态壳行为**：路由、状态码、静态壳回退与安全响应头由 HTTP 回归脚本保护；
  改接口或静态壳时必须让它保持通过。证据见 [`scripts/test-web-v2.cjs`](../scripts/test-web-v2.cjs)
  （196 条断言，自己临时构建并启动隔离服务）。

- **写入/清理/打包脚本的路径边界**：任何写入或删除前先解析物理路径，越界、指向 `data/`、
  符号链接逃逸或非法版本号时拒绝且不留任何文件；由
  [`scripts/test-build-release.sh`](../scripts/test-build-release.sh) 兜底，规则细节见
  [`CODE-STANDARDS.md`](../CODE-STANDARDS.md#写入清理打包类脚本必须先解析物理路径再动手)。

- **验收记录必须区分本仓库实测与来源历史证据**：`VALIDATION.md` 中每个数字与结论都要标明归属，
  未执行的验证明确写为未验证；规则见
  [`CODE-STANDARDS.md`](../CODE-STANDARDS.md#验收记录必须区分本仓库独立验收与来源历史证据)。
