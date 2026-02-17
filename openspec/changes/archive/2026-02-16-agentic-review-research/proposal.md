## Why

我们需要为自研的 AI Code Review 服务建立一套可复用、可落地的“agentic review”实现范式，避免仅基于 diff 产生泛泛而谈的审查意见。
通过系统性阅读当下主流开源项目在“上下文构建 / agent 取证 / skill(规则包) 路由”上的实现细节，沉淀成内部可执行的设计与实现指南。

## What Changes

- 拉取若干关键开源仓库到本地专门目录（保留供后续阅读），并固定版本/commit 以便复现。
- 输出一份结构化的源码阅读计划：每个项目要看哪些模块、看完要回答哪些设计问题、要提取哪些可复用模式。
- 产出关键实现文档到 `docs/`：
  - 上下文构建（Evidence Pack）如何做（符号级上下文、call sites、token 预算）
  - agent 取证（工具白名单、失败恢复、结果摘要）如何做
  - skills/规则包（Router → Skills → Aggregator）如何做（冲突处理、配置示例、评测指标）

## Capabilities

### New Capabilities

- `repo-pull-layout`: 定义要拉取的开源仓库清单、拉取目录结构、版本固定与更新策略
- `source-reading-plan`: 定义阅读目标、问题清单、关键模块定位方法（从代码入口到核心实现）
- `agentic-review-notes`: 产出关键实现总结文档到 `docs/`，形成可直接指导实现的设计笔记

### Modified Capabilities

- （无）

## Impact

- 新增一个只读的第三方源码目录（不删除，供长期阅读/复盘）
- 新增若干 `docs/` 文档（总结与指南）
- 不修改现有产品代码；这是一次“调研+沉淀”的工作流
