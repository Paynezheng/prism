# 阅读计划：Agentic Review 开源仓库

目标：理解成熟开源 agent 在以下三个方面的常见做法与工程落点：

- 上下文构建（不仅仅是 raw diff）
- 证据收集与编排（“取证 agent / evidence agent”）
- 技能 / 规则 / 指令路由（skills routing）

本文按仓库组织：每个仓库都包含要回答的问题、可直接跳转的源码入口、以及推荐的阅读顺序。

---

## 1. PR-Agent（Qodo Merge）

关注点：面向 PR 的 diff 处理、动态上下文、token 感知压缩、可配置的审查提示词与标签。

### 关键问题
- 它如何把原始 PR diff 转换成“受 token 预算约束”的 patch 集合？
- 它如何在 hunk 周围补充额外上下文，以及“动态上下文（dynamic context）”是怎么实现的？
- 审查提示词、标签、security/test 等要求是怎么配置与加载的？

### 分层映射（面向我们的 AI Review 服务）
- 上下文选择入口：`pr_agent/algo/pr_processing.py`、`pr_agent/algo/git_patch_processing.py`
- 工具执行层：`pr_agent/tools/*`（PRReviewer 及相关工具）
- 状态/记忆层：整体偏“按次运行、弱状态”；主要依赖进程内的 token 预算与选择逻辑（重点追踪 token handler 与 diff fitting）
- 配置/规则机制：`pr_agent/settings/*.toml`、`pr_agent/config_loader.py`

### 入口文件
- 核心 diff 处理 / 上下文构建：
  - [../third_party/agentic-review-sources/pr-agent/pr_agent/algo/pr_processing.py](../../third_party/agentic-review-sources/pr-agent/pr_agent/algo/pr_processing.py)
  - [../third_party/agentic-review-sources/pr-agent/pr_agent/algo/git_patch_processing.py](../../third_party/agentic-review-sources/pr-agent/pr_agent/algo/git_patch_processing.py)
- PR 审查编排：
  - [../third_party/agentic-review-sources/pr-agent/pr_agent/tools/pr_reviewer.py](../../third_party/agentic-review-sources/pr-agent/pr_agent/tools/pr_reviewer.py)
- 配置与 prompts：
  - [../third_party/agentic-review-sources/pr-agent/pr_agent/config_loader.py](../../third_party/agentic-review-sources/pr-agent/pr_agent/config_loader.py)
  - [../third_party/agentic-review-sources/pr-agent/pr_agent/settings/configuration.toml](../../third_party/agentic-review-sources/pr-agent/pr_agent/settings/configuration.toml)
  - [../third_party/agentic-review-sources/pr-agent/pr_agent/settings/pr_reviewer_prompts.toml](../../third_party/agentic-review-sources/pr-agent/pr_agent/settings/pr_reviewer_prompts.toml)
- 算法说明文档（先看高层概念，再回读代码更省力）：
  - [../third_party/agentic-review-sources/pr-agent/docs/docs/core-abilities/dynamic_context.md](../../third_party/agentic-review-sources/pr-agent/docs/docs/core-abilities/dynamic_context.md)
  - [../third_party/agentic-review-sources/pr-agent/docs/docs/core-abilities/compression_strategy.md](../../third_party/agentic-review-sources/pr-agent/docs/docs/core-abilities/compression_strategy.md)

### 推荐阅读顺序
1. 先快速浏览 dynamic context 与 compression 的文档，形成“它想解决什么问题”的直觉。
2. 阅读 `pr_processing.get_pr_diff` 与 `pr_generate_extended_diff`：理解 diff 如何被扩展，并且如何受 token 预算约束。
3. 阅读 `git_patch_processing.extend_patch` / `process_patch_lines`：理解 hunk 级别的上下文扩展细节。
4. 阅读 `PRReviewer`：看 diff + config + prompts 如何被组装成一次完整的 review 请求。

---

## 2. Sweep

关注点：PR diff 的结构化表示、patch 分组、以及多轮（multi-pass）审查编排。

### 关键问题
- Sweep 如何把 GitHub PR 变化转换为结构化对象（例如 `PRChange`、`Patch`）并附带注释（annotation）？
- 在发送给模型之前，它如何对 patches 做分组与摘要？
- 它如何把已有的 review comments、PR 元信息等融入证据（evidence）？

### 分层映射（面向我们的 AI Review 服务）
- 上下文选择入口：`sweepai/handlers/review_pr.py`、`sweepai/core/review_utils.py`
- 工具执行层：handlers + GitHub utilities（`sweepai/utils/github_utils.py`），以及（如果存在）lint/test 钩子
- 状态/记忆层：请求内对象（`PRChange`、`Patch`）为主；embedding/cluster 是否缓存需要在 `review_utils.py` 里确认
- 配置/规则机制：`sweepai/config/*`（以及 handlers 中使用的 env/config 模式）

### 入口文件
- Review 入口：
  - [../third_party/agentic-review-sources/sweep/sweepai/handlers/review_pr.py](../../third_party/agentic-review-sources/sweep/sweepai/handlers/review_pr.py)
- PR diff 提取与结构化：
  - [../third_party/agentic-review-sources/sweep/sweepai/core/review_utils.py](../../third_party/agentic-review-sources/sweep/sweepai/core/review_utils.py)
- Review prompts 与输出格式：
  - [../third_party/agentic-review-sources/sweep/sweepai/core/review_prompts.py](../../third_party/agentic-review-sources/sweep/sweepai/core/review_prompts.py)
- GitHub patch / file diff 工具：
  - [../third_party/agentic-review-sources/sweep/sweepai/utils/github_utils.py](../../third_party/agentic-review-sources/sweep/sweepai/utils/github_utils.py)
  - [../third_party/agentic-review-sources/sweep/sweepai/utils/ticket_rendering_utils.py](../../third_party/agentic-review-sources/sweep/sweepai/utils/ticket_rendering_utils.py)

### 推荐阅读顺序
1. 从 `review_pr.review_pr` 开始，先跑通端到端流程。
2. 深入 `review_utils.get_pr_changes`：看 `PRChange` / `Patch` 是如何构建的。
3. 阅读 `cluster_patches`、`format_all_pr_changes_by_groups`、`group_vote_review_pr`：理解“证据如何被分组与摘要”。
4. 最后浏览 `review_prompts.py`：理解 patches + metadata 如何被格式化成 prompt。

---

## 3. Continue

关注点：IDE agent 的上下文提供器（context providers）、可配置的上下文拼装、终端命令安全评估、以及“技能即工具（skills as tools）”。

### 关键问题
- Continue 如何定义统一的 context provider 接口，并从配置中组装出 providers 列表？
- 它如何把 IDE/editor state、embeddings provider、reranker 注入到 providers 中？
- Markdown skills 是如何被加载并暴露为工具（tools）的？
- 终端命令执行前，它如何评估安全性（尤其是危险命令、变量替换、命令替换等）？

### 分层映射（面向我们的 AI Review 服务）
- 上下文选择入口：`core/config/loadContextProviders.ts`、`core/context/providers/*`
- 工具执行层：CLI/extension 的 tool handlers + terminal security evaluator（`packages/terminal-security/*`）
- 状态/记忆层：provider cache/index（docs/codebase providers），以及 embeddings/reranker（以 extras 形式传入 provider）
- 配置/规则机制：`core/config/*` 的配置加载与 schema、slash command 配置数组

### 入口文件
- Context providers 的装配：
  - [../third_party/agentic-review-sources/continue/core/config/loadContextProviders.ts](../../third_party/agentic-review-sources/continue/core/config/loadContextProviders.ts)
  - [../third_party/agentic-review-sources/continue/core/context/providers](../../third_party/agentic-review-sources/continue/core/context/providers)
- Provider 相关核心类型（理解 inputs/outputs 很关键）：
  - [../third_party/agentic-review-sources/continue/core/index.d.ts](../../third_party/agentic-review-sources/continue/core/index.d.ts)
- 终端命令安全：
  - [../third_party/agentic-review-sources/continue/packages/terminal-security/src/evaluateTerminalCommandSecurity.ts](../../third_party/agentic-review-sources/continue/packages/terminal-security/src/evaluateTerminalCommandSecurity.ts)
- CLI 中的 skills 作为工具：
  - [../third_party/agentic-review-sources/continue/extensions/cli/src/tools/skills.ts](../../third_party/agentic-review-sources/continue/extensions/cli/src/tools/skills.ts)

### 推荐阅读顺序
1. 阅读 `loadConfigContextProviders`：理解默认 provider + 配置 provider 如何被组合。
2. 浏览 `core/index.d.ts` 中 `ContextProviderDescription` / `ContextProviderExtras`：搞清楚每个 provider 能拿到什么信息。
3. 阅读 `evaluateTerminalCommandSecurity`：理解命令分类与“防绕过”的设计。
4. 阅读 CLI 的 `skillsTool`：理解 Markdown skills 的发现、加载与调用方式。

---

## 4. Cline

关注点：基于 `SKILL.md` 的技能系统、发现与优先级规则，以及 `use_skill` 工具处理器。

### 关键问题
- 全局 skills 与项目 skills 如何被发现并合并？优先级如何处理？
- Cline 如何约束 SKILL.md 的 frontmatter schema（name/description）与目录命名规范？
- `use_skill` 如何作为 tool 被接入执行链，并且支持开关与 telemetry？

### 分层映射（面向我们的 AI Review 服务）
- 上下文选择入口：skill discovery（扫描路径 + 合并优先级）
- 工具执行层：`use_skill` handler（`UseSkillToolHandler.ts`）及工具管线
- 状态/记忆层：skills registry + enabled/disabled 开关（通常以用户/项目设置持久化）
- 配置/规则机制：目录约定（如 `.cline/skills`、`.agents/skills`）与 frontmatter 校验

### 入口文件
- skills 发现与加载：
  - [../third_party/agentic-review-sources/cline/src/core/context/instructions/user-instructions/skills.ts](../../third_party/agentic-review-sources/cline/src/core/context/instructions/user-instructions/skills.ts)
  - [../third_party/agentic-review-sources/cline/src/shared/skills.ts](../../third_party/agentic-review-sources/cline/src/shared/skills.ts)
- skills tool handler：
  - [../third_party/agentic-review-sources/cline/src/core/task/tools/handlers/UseSkillToolHandler.ts](../../third_party/agentic-review-sources/cline/src/core/task/tools/handlers/UseSkillToolHandler.ts)
- Host / 依赖注入（可选深入）：
  - [../third_party/agentic-review-sources/cline/src/hosts/host-provider.ts](../../third_party/agentic-review-sources/cline/src/hosts/host-provider.ts)

### 推荐阅读顺序
1. 先看 `discoverSkills` / `getAvailableSkills` / `getSkillContent`：理解发现与优先级模型。
2. 阅读 `UseSkillToolHandler.execute`：理解 skills 如何被启用、激活、记录。
3. 如需理解 UI/宿主如何接入 tools，再读 `host-provider.ts`。

---

## 5. Aider

关注点：repo map（全仓库符号级地图）如何构建与缓存，以及它如何把“全局上下文”喂给模型。

### 关键问题
- Aider 如何用 tree-sitter + grep-ast 构建跨语言的 repo map，并进行缓存？
- definitions/references 如何被转成图结构并做 PageRank 风格的排序？
- 它如何把对话中提到的文件与标识符（identifiers）纳入排序权重？
- repo map 的 token 预算如何选择与约束？

### 分层映射（面向我们的 AI Review 服务）
- 上下文选择入口：`aider/repomap.py`（repo map 构建与排序）
- 工具执行层：CLI 命令路由 +（如存在）shell/tool wrappers（与 repo map、linter 集成相关）
- 状态/记忆层：repo map 缓存（例如 tags cache 目录）+ 基于文件 mtime 的增量重建
- 配置/规则机制：`aider/models.py` 中的 model/options flags（例如 repo map 开关与 token 预算）

### 入口文件
- repo map 核心实现：
  - [../third_party/agentic-review-sources/aider/aider/repomap.py](../../third_party/agentic-review-sources/aider/aider/repomap.py)
- model options 与 `use_repo_map`：
  - [../third_party/agentic-review-sources/aider/aider/models.py](../../third_party/agentic-review-sources/aider/aider/models.py)
- linter 与 tree-sitter 集成（可选）：
  - [../third_party/agentic-review-sources/aider/aider/linter.py](../../third_party/agentic-review-sources/aider/aider/linter.py)

### 推荐阅读顺序
1. 先浏览 README 中 repo map 的概念说明。
2. 阅读 `RepoMap.get_repo_map`：理解 token 预算与“chat 提及文件 vs 非提及文件”的处理。
3. 阅读 `get_ranked_tags`：理解 tags 提取 + 图排序的实现。
4. 回看 `models.py` 里 `use_repo_map` / `get_repo_map_tokens`：理解不同模型上下文窗口如何影响 repo map 大小。

---

## 跨仓库对比阅读策略

1. **第一遍：端到端跑通主流程**
   - PR-Agent / Sweep：从 review 入口走到“组 prompt → 调模型 → 出评论”的全链路。
   - Continue / Cline：关注 tools 与 skills 是怎么被发现、校验、注入 agent loop 的。
   - Aider：聚焦 repo map 如何构建、如何被消费。

2. **第二遍：对比上下文构建模式**
   - 对比 PR-Agent/Sweep（diff 扩展 + 压缩）与 Aider（符号图 + 排序）以及 Continue（可配置 providers）。

3. **第三遍：抽取可复用设计**
   - 将复用模式沉淀到本文档仓库的核心总结文档中（目前英文版在 `docs/` 根目录）：
     - [../docs/agentic-review-context-building.md](../agentic-review-context-building.md)
     - [../docs/agentic-review-evidence-agent.md](../agentic-review-evidence-agent.md)
     - [../docs/agentic-review-skills-routing.md](../agentic-review-skills-routing.md)

