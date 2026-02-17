# OpenHands 代码阅读计划

**目标：** 深入理解 OpenHands 在上下文构建、agent取证、skill功能方面的实现

**版本：** Commit 5f958ab (2026-02-12)

---

## 阅读模块规划

### 模块 1: 上下文构建 (Context Building)

**核心问题：**
- OpenHands 如何管理对话历史和上下文窗口？
- Memory condenser 如何压缩和总结事件流？
- 如何处理 token 限制和上下文溢出？

**重点文件：**
1. `openhands/memory/conversation_memory.py` - 对话内存管理
2. `openhands/memory/memory.py` - 主内存接口
3. `openhands/memory/condenser/condenser.py` - 压缩器基类
4. `openhands/memory/condenser/impl/llm_summarizing_condenser.py` - LLM 总结压缩器
5. `openhands/memory/condenser/impl/conversation_window_condenser.py` - 对话窗口压缩器
6. `openhands/memory/view.py` - 事件视图

**阅读顺序：**
1. Memory 基础概念：view.py → memory.py
2. 对话历史管理：conversation_memory.py
3. 压缩器机制：condenser/condenser.py
4. 具体实现：llm_summarizing_condenser.py, conversation_window_condenser.py

---

### 模块 2: Agent 取证/执行 (Agent Evidence Collection & Execution)

**核心问题：**
- Agent 如何收集和管理执行过程中的证据（actions & observations）？
- State 如何记录和序列化 agent 会话状态？
- 如何处理工具调用的结果（observations）？

**重点文件：**
1. `openhands/controller/state/state.py` - 状态管理
2. `openhands/controller/agent.py` - Agent 抽象
3. `openhands/controller/agent_controller.py` - Agent 控制器
4. `openhands/events/action/` - 各种 Action 定义
5. `openhands/events/observation/` - 各种 Observation 定义
6. `openhands/agenthub/codeact_agent/codeact_agent.py` - CodeActAgent 实现

**阅读顺序：**
1. 核心抽象：agent.py → state/state.py
2. 控制循环：agent_controller.py
3. 事件系统：events/action/, events/observation/
4. 实际 agent 实现：codeact_agent.py

---

### 模块 3: Skill 功能实现 (Microagent/Skill System)

**核心问题：**
- OpenHands 如何实现 microagent 系统？
- Microagent 如何被调用和路由？
- 如何定义和组织不同的 skills？

**重点文件：**
1. `openhands/microagent/microagent.py` - Microagent 基类
2. `openhands/microagent/types.py` - Microagent 类型定义
3. `.openhands/microagents/` - 具体 microagent 实现
4. `openhands/agenthub/loc_agent/` - LOC (Lines of Code) agent
5. `openhands/resolver/` - Issue/PR resolver

**阅读顺序：**
1. Microagent 基础：microagent.py → types.py
2. 具体实现：浏览 .openhands/microagents/ 目录下的示例
3. 应用场景：loc_agent/, resolver/

---

## 补充阅读

### LLM 集成
- `openhands/llm/llm.py` - LLM 接口抽象

### 运行时环境
- `openhands/runtime/` - 沙箱运行时

### 安全机制
- `openhands/security/` - 安全工具和策略

---

## 输出文档计划

### 文档 1: `openhands-context-building.md`
- Memory 系统架构
- Condenser 压缩策略（LLM 总结、滑动窗口、结构化总结）
- Token 预算管理
- 与其他项目对比

### 文档 2: `openhands-evidence-execution.md`
- State 管理机制
- Action/Observation 事件系统
- Agent 控制循环
- 错误处理和重试

### 文档 3: `openhands-microagent-skills.md`
- Microagent 架构
- Skill 定义和调用
- Agent 委托机制
- 实际应用场景

---

**开始阅读时间：** 2026-02-16
