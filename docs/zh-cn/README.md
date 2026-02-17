# docs 中文翻译（zh-CN）

本目录用于存放 `docs/` 下文档的中文版本，目标是让中文读者可以直接阅读、检索、引用。

## 基本约定（避免“机翻腔”）

- **不改动英文原文**：英文仍然是“上游来源”，中文是可维护的镜像。
- **代码与字面量不翻译**：代码块、命令、配置键、文件路径、类名/函数名/变量名、正则表达式保持原样。
- **术语统一**：高频概念使用固定译法；首次出现可在括号里保留英文。
- **中文写作优先**：
  - 英文长句拆短句；
  - 先结论后解释；
  - 能列表就列表；
  - 被动语态尽量改为主动表达。
- **链接策略**：
  - 若中文对应文档已存在，链接指向中文；
  - 否则链接临时指向英文（从 `docs/zh-cn/` 用 `../` 回到英文文档）。

## 术语表

见 [glossary.md](glossary.md)。

## 翻译进度（按 `docs/` 原文件）

- [x] [oss-repos-lock.md](oss-repos-lock.md)
- [x] [reading-plan-agentic-review.md](reading-plan-agentic-review.md)
- [x] [reading-plan-openhands.md](reading-plan-openhands.md)（原文已是中文，做镜像）
- [ ] agentic-review-context-building.md
- [ ] agentic-review-evidence-agent.md
- [x] agentic-review-skills-routing.md
- [x] openhands-context-building.md
- [x] openhands-evidence-execution.md
- [x] openhands-microagent-skills.md
- [x] AI-Tools-Research-Report.md

## 更新流程（建议）

1. 英文文档变更后，优先更新术语表（如新增概念）。
2. 按章节增量更新中文稿，避免一次性大段编辑导致审阅困难。
3. 更新完成后，快速自检：标题层级、代码块 fence、表格、相对链接。
