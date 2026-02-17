# 术语表（zh-CN）

本表用于保持跨文档术语一致，减少“同义多译”带来的理解成本。

| English | 中文建议译法 | 说明 / 何时保留英文 |
|---|---|---|
| Evidence Pack | 证据包 | 可在首次出现处写作“证据包（Evidence Pack）”。 |
| Evidence Agent | 取证 Agent / 证据 Agent | 强调“先收集证据再写审查”。 |
| Context building | 上下文构建 | 通常不翻成“语境”。 |
| Dynamic context | 动态上下文 | 常见于 PR-Agent 的 hunk 扩展策略。 |
| Token budget | token 预算 | 保留 token 不翻“令牌”。 |
| Context window | 上下文窗口 | 模型最大输入窗口。 |
| Context provider | 上下文提供器 | Continue 语境下的 provider。 |
| Skill | 技能 / 规则包 | 视语境而定：偏“能力模块”用“技能”，偏“规则集合”可用“规则包”。 |
| Router | 路由器 | Router → Skills → Aggregator 三段式。 |
| Aggregator | 聚合器 | 负责去重/合并/排序/输出。 |
| Tool execution | 工具执行 | 指受控命令/工具调用层。 |
| Allowlist / whitelist | 白名单（允许列表） | 建议用“允许列表”或“白名单”，全文保持一致。 |
| Sandbox | 沙箱 | 运行命令的隔离环境。 |
| Observation | 观察 / 观察事件 | OpenHands 的事件模型里常用。 |
| Action | 动作 / 动作事件 | 同上。 |
| State | 状态 | agent 会话状态/执行状态。 |
| Memory | 记忆 / 内存 | 视语境：系统内存/对话记忆。 |
| Condenser | 压缩器 / 凝缩器 | OpenHands memory condenser。建议“压缩器”。 |
| Multi-pass | 多轮 | Sweep 的多轮 review / 投票策略。 |
| Truncation | 截断 | 输出截断/上下文截断。 |
