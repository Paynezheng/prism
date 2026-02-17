## Context

本 change 的目标是“调研+沉淀”，而不是直接实现 AI review 服务。
我们要在本仓库中形成一套可复用的阅读路径与结论文档，聚焦三个机制：

- **上下文构建**：从 diff/PR 元信息出发，构建 Evidence Pack（符号级上下文、引用点、token 预算）
- **agent 取证**：受控工具调用（bash/命令）、失败恢复、工具结果摘要
- **skills/规则包**：按模块路由规则集（Router → Skills → Aggregator），处理冲突与一致性

约束：

- 拉取的开源仓库必须放到专门目录，且默认不删除/不覆盖，便于后续反复阅读。
- 结论文档必须能指向具体源码位置（repo + path），避免“凭经验总结”。

## Goals / Non-Goals

**Goals:**

- 在本仓库新增一个固定的第三方源码目录（只读研究用途），并记录 repo URL + pinned revision。
- 为每个目标仓库产出“读什么/为什么/要回答什么问题”的阅读计划。
- 在 `docs/` 产出可直接指导实现的关键机制文档（Evidence Pack、取证 agent、skills 路由）。

**Non-Goals:**

- 不在本 change 中实现完整的 AI review 服务端（GitHub App/CI 集成等）。
- 不追求覆盖所有开源项目；以少量代表项目为主，保证可读可复现。
- 不引入复杂的向量数据库/RAG 平台作为前置依赖（必要时在后续 change 再做）。

## Decisions

1) **仓库拉取目录**

- 选择在仓库根目录下创建 `third_party/agentic-review-sources/` 存放第三方源码。
- 理由：隔离第三方代码与本项目文档/配置，且便于 `.gitignore`/权限控制。

2) **目标项目选择（先小而精）**

优先覆盖三个核心机制的代表项目：

- PR review/机器人：PR-Agent、Sweep
- IDE/上下文构建：Cline、Continue
- CLI/diff 驱动：Aider
- 需要时补充：OpenHands（工具链/沙箱）、Repomix（打包/压缩）

理由：覆盖 PR 集成、IDE 上下文、终端 agent 三种形态，足够提炼共同模式。

3) **版本固定**

- 默认使用 shallow clone（`--depth 1`）
- 把每个 repo 的 pinned commit SHA 记录到 `docs/oss-repos-lock.md`

理由：保证笔记可复现；避免“主分支变化导致结论不一致”。

4) **阅读与取证方式**

- 以确定性工具优先：`git grep`/`rg`/`git log`/`git blame`
- 只在必要时引入语义检索；本阶段先通过“符号/路径/入口点”定位核心实现

理由：更可控、更易复现、成本更低。

## Risks / Trade-offs

- **[风险]** 仓库体积大、依赖多 → **Mitigation**：浅克隆、只读阅读、按模块抽样
- **[风险]** 结论漂移（上游更新） → **Mitigation**：锁定 commit、文档标注日期与 revision
- **[风险]** 不同项目实现差异大难以归纳 → **Mitigation**：先抽象共同 pipeline（Evidence→Findings），再列“项目差异点”

## Migration Plan

此变更为“文档与研究材料”性质，无运行时迁移。

执行步骤（按 tasks.md）：

1. 创建并初始化第三方源码目录（并配置忽略规则）
2. 拉取选定仓库并记录 pinned revision
3. 按阅读计划定位关键模块，产出总结文档到 `docs/`

## Open Questions

- 目标 AI review 服务最终部署形态：GitHub App / GitLab / 内网服务 / IDE 插件？
- 优先支持的语言栈（TypeScript / Python / Go）会影响“工具链取证”的默认命令与规则包。
