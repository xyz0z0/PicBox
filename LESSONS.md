# Lessons from building PicBox

本文件记录**开发 PicBox 自身代码时反复踩到的错误模式**；每次修改代码之前都要先读。

- 一条规则在**三个不同日期**被踩到 3 次及以上，就升级进 [`docs/development-contracts.md`](docs/development-contracts.md)（配合回归用例兜底），并在本文件文末只留一个指针，不在两个文件里各写一份。
- 证据一律用**绝对日期**（`YYYY-MM-DD`）和可回查的提交 hash / issue 编号；**写不出证据的规则删掉**。
- `Seen` 计数 = 被踩到的次数；括号里是每次发生的绝对日期。
- 本仓库未接入 `tools/dev_lessons.py`（规范文档阶段不引入校验脚本），格式由改动者与 review 人工核对：缺少 `Why` / `How to apply` / `Evidence` / `Seen`、缺少绝对日期或使用「上周/最近」等相对时间时，该条不算有效记录。

## 活跃

<!-- 首次记录真实踩坑后，按下方格式添加条目并删除本注释：

### <一句话规则标题>

**Why:** 说明踩坑原因与实际代价。

**How to apply:** 说明具体可执行的检查或编码动作。

**Evidence:**
- `YYYY-MM-DD` 提交 `abcdef1`（或 `#123`）：发生了什么、怎么修的。

**Seen:** 1× (YYYY-MM-DD).

-->

## 已升级到 development-contracts.md

<!-- 升级后在此保留单行指针即可 -->
