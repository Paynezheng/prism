# OpenHands 上下文构建实现（Context Building Implementation）

**目的：**分析 OpenHands 的记忆与上下文管理系统，重点关注其如何支撑长时间运行的 agent 会话。

**来源项目：**OpenHands（原 OpenDevin）  
**Commit：**5f958ab（2026-02-12）

**交叉参考：**代码阅读计划见 [reading-plan-openhands.md](./reading-plan-openhands.md)。

---

## 目录

1. [概述](#概述)
2. [记忆系统架构](#记忆系统架构)
3. [对话记忆（Conversation Memory）](#对话记忆conversation-memory)
4. [记忆压缩器流水线（Memory Condenser Pipeline）](#记忆压缩器流水线memory-condenser-pipeline)
5. [压缩策略（Condensation Strategies）](#压缩策略condensation-strategies)
6. [Token 预算管理](#token-预算管理)
7. [与其他项目的对比](#与其他项目的对比)
8. [建议](#建议)

---

## 概述

**OpenHands 的记忆系统**要解决长时间运行 agent 的核心难题：**如何把“无限增长的执行历史”塞进“有上限的 LLM 上下文窗口”**。

与代码审查类 agent（一次性分析单个 PR）不同，OpenHands 的 agent 可能连续运行数小时甚至数天，期间会累积成千上万条动作与观测（actions/observations）。系统必须同时做到：

1. **保留关键事实**：不能丢任务需求、代码状态或用户指令
2. **压缩旧事件**：把较早的历史总结/折叠，从而释放上下文空间
3. **保持连贯性**：让 LLM 仍能理解对话流与执行脉络
4. **处理 token 预算**：既要尊重硬限制（模型上下文窗口），也要尊重软限制（用户偏好/配置）

**关键创新：**一个**多阶段的压缩器流水线（multi-stage condenser pipeline）**，按不同策略逐步压缩事件历史。

**架构分层：**

| 层 | 目的 | 关键组件 |
|-------|---------|----------------|
| **View** | 事件过滤 | `View.from_events()` - 遵循“压缩标记”过滤历史 |
| **ConversationMemory** | 消息格式化 | 把 events → LLM messages（工具调用、图片、文本等） |
| **Condenser** | 历史压缩 | `LLMSummarizingCondenser`, `ConversationWindowCondenser` |
| **Memory** | 信息检索 | Microagent 知识、workspace 上下文 |

**数据流：**
```
Raw Events → View (filter condensed) → Condenser (compress if needed) 
  → ConversationMemory (format) → LLM Messages
```

来源：`openhands/memory/` 目录

## 记忆系统架构

### 核心组件

**1. View** - 过滤后的事件序列

来源：`openhands/memory/view.py`

```python
class View(BaseModel):
    """Linearly ordered view of events ready for LLM input."""
    
    events: list[Event]
    unhandled_condensation_request: bool = False
    forgotten_event_ids: set[int] = set()  # Compressed event IDs
```

**关键方法：**`View.from_events(events)` - 静态工厂方法，主要做：
- 扫描 `CondensationAction` 事件
- 标记被“遗忘”的事件（`forgotten_event_ids`）
- 在 `summary_offset` 位置插入 summary
- 检测是否存在未处理的压缩请求（unhandled condense requests）

**示例：压缩前后对比**

```python
# Before condensation
events = [
    SystemMessage(...),
    UserMessage("Fix bug in parser.py"),
    AgentAction(read file="parser.py"),
    Observation(content="...1000 lines..."),
    AgentAction(edit file="parser.py"),
    Observation("File written"),
    ...  # 100+ more events
]

# After condensation (View.from_events)
view.events = [
    SystemMessage(...),
    UserMessage("Fix bug in parser.py"),
    AgentCondensationObservation("Summary: Agent read parser.py (1000 lines), made edits..."),
    ...  # Recent 50 events
]
view.forgotten_event_ids = {3, 4, 5, 6, ...}  # Old event IDs
```

**2. Memory** - 信息检索编排器

来源：`openhands/memory/memory.py:42-405`

```python
class Memory:
    """Listens to EventStream for RecallAction, publishes RecallObservation."""
    
    event_stream: EventStream
    repo_microagents: dict[str, RepoMicroagent]
    knowledge_microagents: dict[str, KnowledgeMicroagent]
    
    repository_info: RepositoryInfo | None
    runtime_info: RuntimeInfo | None
```

**职责：**
- 从 `openhands/skills/` 加载全局 microagents
- 从 `~/.openhands/microagents/` 加载用户 microagents
- 处理 `RecallAction`（workspace 上下文、知识检索）
- 将 repo 结构、运行时信息注入上下文

**Recall 类型：**
- `WORKSPACE_CONTEXT` - 仓库结构、运行环境、microagent 知识
- `KNOWLEDGE` - 触发 microagent 输出（例如“如何使用 pytest”）

**3. ConversationMemory** - Event → Message 转换器

来源：`openhands/memory/conversation_memory.py:57-899`

```python
class ConversationMemory:
    """Processes event history into coherent conversation for the agent."""
    
    def process_events(
        self,
        condensed_history: list[Event],
        initial_user_action: MessageAction,
        forgotten_event_ids: set[int],
        max_message_chars: int | None,
        vision_is_active: bool,
    ) -> list[Message]:
        """Convert state history into LLM messages."""
```

**关键转换：**
- `Action` → `Message(role="assistant")`（含 tool calls）
- `Observation` → `Message(role="tool")`（工具结果）
- `MessageAction` → `Message(role="user")`
- 处理 vision（`ImageContent` 中的 image URLs）
- 大 Observation 截断（`max_message_chars`）

**工具调用处理（function calling 模式）：**

```python
# Pending tool calls tracker
pending_tool_call_action_messages: dict[str, Message] = {}

# When agent makes tool call:
# 1. Create message with tool_calls
message = Message(
    role="assistant",
    tool_calls=[ToolCall(id="call_123", function="read_file", arguments=...)]
)
pending_tool_call_action_messages[response_id] = message

# When observation arrives:
# 2. Create tool result message
tool_result = Message(role="tool", tool_call_id="call_123", content="file content...")

# 3. Once all tool calls are complete, add to messages
messages.append(pending_message)  # The initiating message
messages.append(tool_result)      # The result
```

**4. Condenser** - 历史压缩器

来源：`openhands/memory/condenser/condenser.py`

```python
class Condenser(ABC):
    """Reduce events into a smaller list."""
    
    @abstractmethod
    def condense(self, View) -> View | Condensation:
        """Return compressed view or condensation action."""
```

**两种返回：**
- 返回 `View`：不需要压缩，直接透传
- 返回 `Condensation`：触发压缩，agent 会返回 `CondensationAction`

**RollingCondenser 模式：**

```python
class RollingCondenser(Condenser):
    def should_condense(self, view: View) -> bool:
        """Trigger threshold (e.g., len(view) > max_size)"""
    
    def get_condensation(self, view: View) -> Condensation:
        """Generate CondensationAction with summary"""
    
    def condense(self, view: View) -> View | Condensation:
        if self.should_condense(view):
            return self.get_condensation(view)
        return view
```

---

### 压缩生命周期（Condensation Lifecycle）

**步骤 1：Agent 发现接近上下文上限**

```python
# In agent loop (simplified)
state = current_state()
view_or_condensation = condenser.condensed_history(state)

if isinstance(view_or_condensation, Condensation):
    # Return condensation action instead of regular action
    return view_or_condensation.action
```

**步骤 2：CondensationAction 写入事件流**

```python
condensation_action = CondensationAction(
    forgotten_events_start_id=10,
    forgotten_events_end_id=50,
    forgotten=[10, 11, 12, ..., 50],  # Event IDs to forget
    summary="Agent read files, made edits, ran tests...",
    summary_offset=2,  # Insert summary after event 2
)
```

**步骤 3：下一轮迭代，View 过滤事件**

```python
# View.from_events() detects CondensationAction
view = View.from_events(all_events)
# - Removes events with IDs in forgotten set
# - Inserts AgentCondensationObservation at summary_offset
# - Returns compressed view
```

**步骤 4：Agent 在压缩后的上下文上继续执行**

此时 LLM 看到的内容类似：
```
SystemMessage(...)
UserMessage("Fix bug")
AgentCondensationObservation("Summary of first 40 events: ...")
... recent 50 events ...
```

---

## 对话记忆（Conversation Memory）

**目的：**把 OpenHands 的 events 变换成 LLM 所需的消息格式（兼容 OpenAI API 风格）。

来源：`openhands/memory/conversation_memory.py`

### 事件处理流水线

**入口函数：**

```python
def process_events(
    self,
    condensed_history: list[Event],
    initial_user_action: MessageAction,
    forgotten_event_ids: set[int],
    max_message_chars: int | None = None,
    vision_is_active: bool = False,
) -> list[Message]:
```

**步骤：**

**1. 确保对话起始正确**

```python
def _ensure_system_message(self, events: list[Event]):
    """Insert SystemMessageAction at start if missing."""
    if not any(isinstance(e, SystemMessageAction) for e in events):
        events.insert(0, SystemMessageAction(content="System prompt..."))

def _ensure_initial_user_message(
    self, events, initial_user_action, forgotten_event_ids
):
    """Ensure conversation starts with user message."""
    # Only re-insert if it's not already present and hasn't been forgotten
    if initial_user_action.id not in forgotten_event_ids:
        # Find position and insert
        ...
```

**2. 将 events 转换为 messages**

```python
for event in events:
    if isinstance(event, Action):
        messages_to_add = self._process_action(action=event, ...)
    elif isinstance(event, Observation):
        messages_to_add = self._process_observation(obs=event, ...)
```

**Action → Message 映射：**

| Action Type | Message Role | Special Handling |
|-------------|--------------|------------------|
| `MessageAction(source='user')` | `user` | 直接文本或图片内容 |
| `MessageAction(source='agent')` | `assistant` | agent 的对话/输出 |
| `CmdRunAction`, `FileReadAction`, etc. | `assistant` | 若启用 function calling 则生成 tool calls |
| `AgentThinkAction` | 通常跳过 | 内部推理 |

**Observation → Message 映射：**

| Observation Type | Message Role | Special Handling |
|-----------------|--------------|------------------|
| `CmdOutputObservation` | `tool` | 若设置 `max_message_chars` 则截断 |
| `FileReadObservation` | `tool` | 截断大文件 |
| `IPythonRunCellObservation` | `tool` | 代码执行结果 |
| `BrowserOutputObservation` | `tool` | 若启用 SOM 可视浏览，截图作为 ImageContent |
| `AgentCondensationObservation` | `assistant` | summary 注入 |

**3. 处理 function calling（tool use）**

**问题：**LLM 期待 tool calls 的序列顺序固定：
1. assistant 消息包含 `tool_calls` 数组
2. tool 消息通过 `tool_call_id` 回填对应结果

```python
# Track pending tool calls
pending_tool_call_action_messages: dict[str, Message] = {}
tool_call_id_to_message: dict[str, Message] = {}

# When processing an action that makes tool calls:
message = Message(
    role="assistant",
    content=None,
    tool_calls=[
        ToolCall(id="call_abc", function="read_file", arguments={"path": "test.py"}),
        Tool Call(id="call_def", function="cmd_run", arguments={"command": "pytest"}),
    ]
)
pending_tool_call_action_messages[response_id] = message

# When processing observations:
tool_result = Message(
    role="tool",
    tool_call_id="call_abc",
    content="import pytest\n..."
)
tool_call_id_to_message["call_abc"] = tool_result

# Check completion
if all(tool_call.id in tool_call_id_to_message for tool_call in message.tool_calls):
    # All tool calls complete, add to messages
    messages.append(pending_message)  # Initiating message
    for tool_call in pending_message.tool_calls:
        messages.append(tool_call_id_to_message[tool_call.id])
```

**4. 视觉（Vision）支持：图片内容**

```python
def _is_valid_image_url(url: str | None) -> bool:
    return bool(url and url.strip())

# For BrowserOutputObservation with screenshot
if vision_is_active and enable_som_visual_browsing:
    if self._is_valid_image_url(obs.screenshot):
        content=[
            TextContent(text=obs.get_agent_obs_text_representation()),
            ImageContent(image_urls=[obs.screenshot])
        ]
```

**5. 应用最终格式化**

```python
def _apply_user_message_formatting(self, messages):
    """Add double newline between consecutive user messages."""
    for i, msg in enumerate(messages):
        if msg.role == 'user' and prev_role == 'user':
            # Add separation
            msg.content[0].text = '\n\n' + msg.content[0].text
```

**6. 过滤不完整的 tool calls**

```python
@staticmethod
def _filter_unmatched_tool_calls(messages):
    """Remove messages with tool calls that have no corresponding results."""
    # Prevents LLM errors from incomplete tool call sequences
```

### 消息内容类型（Message Content Types）

```python
from openhands.core.message import Message, TextContent, ImageContent

# Text message
Message(
    role="user",
    content=[TextContent(text="Read file test.py")]
)

# Image message (multimodal)
Message(
    role="user",
    content=[
        TextContent(text="What's in this screenshot?"),
        ImageContent(image_urls=["https://..."])
    ]
)

# Tool call message
Message(
    role="assistant",
    tool_calls=[ToolCall(id="call_1", function="read_file", ...)]
)

# Tool result message
Message(
    role="tool",
    tool_call_id="call_1",
    content="file contents..."
)
```

---

## 记忆压缩器流水线（Memory Condenser Pipeline）

**OpenHands 使用流水线架构**把多个 condenser 串联起来，每个阶段针对不同问题优化。

来源：`openhands/memory/condenser/impl/pipeline.py`

```python
class CondenserPipeline(Condenser):
    """Chains multiple condensers in sequence."""
    
    def __init__(self, condensers: list[Condenser]):
        self.condensers = condensers
    
    def condense(self, view: View) -> View | Condensation:
        current_view = view
        for condenser in self.condensers:
            result = condenser.condense(current_view)
            if isinstance(result, Condensation):
                return result  # Stop and trigger condensation
            current_view = result  # Continue with modified view
        return current_view
```

**典型流水线（配置示例）：**

```python
pipeline = CondenserPipeline([
    ObservationMaskingCondenser(),       # 1. Mask sensitive observations
    BrowserOutputCondenser(),            # 2. Compress browser screenshots
    ConversationWindowCondenser(),       # 3. Truncate old events (rolling window)
    LLMSummarizingCondenser(llm, ...),   # 4. LLM-based summarization
])
```

**处理流程：**

1. **ObservationMaskingCondenser** - 移除没有对应 action 的 observation（“悬挂观测”）
2. **BrowserOutputCondenser** - 压缩浏览器观测（丢掉大截图，保留文本）
3. **ConversationWindowCondenser** - 应用滚动窗口（保留必要事件 + 近期 ~50%）
4. **LLMSummarizingCondenser** - 若仍然太大，让 LLM 生成 summary

每个 condenser 都可以：
- 透传（`return view`）
- 变换（`return modified_view`）
- 触发压缩（`return Condensation(action=...)`）

---

## 压缩策略（Condensation Strategies）

### 策略 1：LLM Summarizing（主策略）

**来源：**`openhands/memory/condenser/impl/llm_summarizing_condenser.py:17-183`

**目的：**让 LLM 为被遗忘的 events 生成可读的总结。

```python
class LLMSummarizingCondenser(RollingCondenser):
    def __init__(
        self,
        llm: LLM,
        max_size: int = 100,        # Trigger when > 100 events
        keep_first: int = 1,        # Keep first N events (system message)
        max_event_length: int = 10_000,  # Truncate individual events
    ):
```

**触发条件：**

```python
def should_condense(self, view: View) -> bool:
    return len(view) > self.max_size or view.unhandled_condensation_request
```

**压缩算法：**

```python
def get_condensation(self, view: View) -> Condensation:
    # 1. Identify structure
    head = view[:self.keep_first]  # Essential prefix (e.g., SystemMessage)
    target_size = self.max_size // 2  # Compress to half
    events_from_tail = target_size - len(head) - 1  # Space for summary
    
    # 2. Extract previous summary (if exists)
    summary_event = view[self.keep_first]  # AgentCondensationObservation or default
    
    # 3. Identify forgotten events
    forgotten_events = view[self.keep_first : -events_from_tail]
    
    # 4. Build prompt
    prompt = """You are maintaining a context-aware state summary...
    
    Track:
    USER_CONTEXT: (Preserve user requirements, goals)
    TASK_TRACKING: {Active tasks with IDs and statuses - PRESERVE TASK IDs}
    COMPLETED: (Finished tasks with results)
    PENDING: (Remaining tasks)
    CURRENT_STATE: (Variables, data structures)
    CODE_STATE: {File paths, functions, data structures}
    TESTS: {Failing cases, outputs}
    CHANGES: {Code edits}
    DEPS: {Dependencies}
    VERSION_CONTROL_STATUS: {Branch, commits, PR status}
    """
    
    prompt += f'<PREVIOUS SUMMARY>\n{summary_event.content}\n</PREVIOUS SUMMARY>\n'
    
    for event in forgotten_events:
        prompt += f'<EVENT id={event.id}>\n{str(event)}\n</EVENT>\n'
    
    # 5. Call LLM
    response = self.llm.completion(messages=[Message(role='user', content=prompt)])
    summary = response.choices[0].message.content
    
    # 6. Create condensation action
    return Condensation(
        action=CondensationAction(
            forgotten_events_start_id=min(e.id for e in forgotten_events),
            forgotten_events_end_id=max(e.id for e in forgotten_events),
            summary=summary,
            summary_offset=self.keep_first,  # Insert summary after first event
        )
    )
```

**示例 summary 输出：**

```
USER_CONTEXT: Fix FITS card float representation issue
COMPLETED: Modified mod_float() in card.py, all tests passing
PENDING: Create PR, update documentation
CODE_STATE: mod_float() in card.py updated
TESTS: test_format() passed
CHANGES: str(val) replaces f"{val:.16G}"
DEPS: None modified
VERSION_CONTROL_STATUS: Branch: fix-float-precision, Latest commit: a1b2c3d
```

**关键点：**任务感知（task-aware）的总结会刻意保留长会话最关键的上下文。

---

### 策略 2：Conversation Window（滚动截断）

**来源：**`openhands/memory/condenser/impl/conversation_window_condenser.py:16-189`

**目的：**简单滚动窗口：保留必要事件 + 最近一半。

```python
class ConversationWindowCondenser(RollingCondenser):
    def get_condensation(self, view: View) -> Condensation:
        # 1. Identify essential initial events
        system_message = next(e for e in events if isinstance(e, SystemMessageAction))
        first_user_msg = next(e for e in events if isinstance(e, MessageAction) and e.source == USER)
        recall_action = ...  # First RecallAction after user message
        recall_observation = ...  # Its observation
        
        essential_events = [
            system_message.id,
            first_user_msg.id,
            recall_action.id,
            recall_observation.id,
        ]
        
        # 2. Keep roughly half of non-essential events
        num_recent_to_keep = (len(events) - len(essential_events)) // 2
        slice_start_index = len(events) - num_recent_to_keep
        
        # 3. Handle dangling observations at slice start
        # Skip observations without corresponding action
        for i, event in enumerate(events[slice_start_index:]):
            if not isinstance(event, Observation):
                first_valid_index = slice_start_index + i
                break
        
        # 4. Determine forgotten events
        events_to_keep = essential_events + [e.id for e in events[first_valid_index:]]
        forgotten_event_ids = all_event_ids - events_to_keep
        
        return Condensation(
            action=CondensationAction(forgotten_event_ids=forgotten_event_ids)
        )
```

**优点：**
- 快（不需要 LLM 调用）
- 可预测（确定性）
- 保留对话结构

**缺点：**
- 没有语义理解
- 信息被永久丢弃

---

### 策略 3：Structured Summary（结构化总结）

**来源：**`openhands/memory/condenser/impl/structured_summary_condenser.py`

**目的：**通过多轮总结实现结构化信息抽取。

**流程：**

1. 使用 LLM **抽取任务结构**
2. **识别关键事件**（文件变更、测试结果、错误等）
3. 生成带 section 的结构化 summary：
   - Task objectives
   - Completed actions
   - Pending work
   - Code state
   - Error history

**相对 LLMSummarizingCondenser 更“讲究”，但更慢。**

---

### 策略 4：LLM Attention（重要性筛选）

**来源：**`openhands/memory/condenser/impl/llm_attention_condenser.py`

**目的：**让 LLM 判断哪些 events 重要，保留重要的，遗忘其余。

```python
class LLMAttentionCondenser(RollingCondenser):
    def get_condensation(self, view: View) -> Condensation:
        # 1. Show LLM all events with IDs
        prompt = "Which event IDs are important to keep? Return JSON array.\n"
        for event in view:
            prompt += f"ID {event.id}: {truncate(str(event))}\n"
        
        # 2. Get importance scores
        response = self.llm.completion(...)
        important_ids = parse_json_array(response)
        
        # 3. Forget unimportant events
        forgotten = [e.id for e in view if e.id not in important_ids]
        return Condensation(action=CondensationAction(forgotten_event_ids=forgotten))
```

**优点：**语义重要性过滤  
**缺点：**代价高（需要让 LLM 对每个 event 打分）

---

### 策略 5：Browser Output Compression（浏览器输出压缩）

**来源：**`openhands/memory/condenser/impl/browser_output_condenser.py`

**目的：**针对带截图的浏览器观测做专门压缩。

```python
class BrowserOutputCondenser(Condenser):
    def condense(self, view: View) -> View:
        compressed_events = []
        for event in view:
            if isinstance(event, BrowserOutputObservation):
                # Remove screenshot, keep text
                compressed = BrowserOutputObservation(
                    content=event.content,
                    screenshot=None,  # Drop image
                    ...
                )
                compressed_events.append(compressed)
            else:
                compressed_events.append(event)
        
        return View(events=compressed_events)
```

**场景：**视觉浏览会产生大截图；先压缩再进入下一阶段，避免直接撞到 token 上限。

---

### 策略 6：Amortized Forgetting（摊销式遗忘）

**来源：**`openhands/memory/condenser/impl/amortized_forgetting_condenser.py`

**目的：**让遗忘更“平滑”，随时间逐步衰减（指数衰减风格），而不是一次性截断。

**算法要点：**
- 为每个 event 维护“重要性分数”
- 随时间衰减分数
- 低于阈值则遗忘
- 越新的事件重要性越高

**适用：**长会话中，偏好逐渐遗忘，而不是突然“腰斩”历史。

---

## Token 预算管理

**OpenHands 在多个层次管理 token 使用：**

### Level 1：Agent 级配置

```python
class AgentConfig:
    llm_config: LLMConfig
    memory_max_threads: int = 4  # Max conversation threads to track
```

### Level 2：Condenser 配置

```python
class LLMSummarizingCondenserConfig:
    max_size: int = 100          # Trigger condensation at N events
    keep_first: int = 1          # Always keep first N events
    max_event_length: int = 10_000  # Truncate event strings
```

### Level 3：ConversationMemory 截断

```python
def process_events(
    self,
    condensed_history: list[Event],
    max_message_chars: int | None = None,  # Per-message char limit
    ...
):
```

**在 observation 处理阶段截断：**

```python
# openhands/memory/conversation_memory.py
def _process_observation(self, obs, max_message_chars, ...):
    content = obs.content
    
    if max_message_chars:
        content = truncate_content(content, max_chars=max_message_chars)
    
    return Message(role="tool", content=content)
```

**截断工具函数：**

```python
# openhands/events/serialization/event.py
def truncate_content(content: str, max_chars: int = 10_000) -> str:
    if len(content) <= max_chars:
        return content
    
    half = max_chars // 2
    return (
        content[:half] + 
        f"\n\n[... truncated {len(content) - max_chars} chars ...]\n\n" + 
        content[-half:]
    )
```

### Level 4：LLM Token Counting

**OpenHands 使用 LiteLLM 的 token 计数：**

```python
from litellm import token_counter

def count_tokens(messages: list[Message], model: str) -> int:
    return token_counter(model=model, messages=messages)
```

**元数据跟踪：**

```python
# In State.to_llm_metadata()
metadata = {
    'model_name': model_name,
    'agent_name': agent_name,
    'session_id': self.session_id,
    'iteration': self.iteration,
    'num_events': len(self.history),
    # Token counts computed by LLM
    'prompt_tokens': ...,
    'completion_tokens': ...,
}
```

### Token 预算工作流

```
┌─────────────────────┐
│ Raw Event History   │
│ (1000+ events)      │
└──────────┬──────────┘
           │
           ▼
┌─────────────────────┐
│ View.from_events()  │ ◄─── Filters condensed events
│ (800 events)        │
└──────────┬──────────┘
           │
           ▼
┌─────────────────────┐
│ Condenser Pipeline  │
│ 1. Mask observations│
│ 2. Compress browser │
│ 3. Rolling window   │ ◄─── Reduces to ~50 events
│ 4. LLM summarize    │
└──────────┬──────────┘
           │
           ▼
┌─────────────────────┐
│ ConversationMemory  │
│ - Truncate obs      │ ◄─── max_message_chars
│ - Format messages   │
└──────────┬──────────┘
           │
           ▼
┌─────────────────────┐
│ Final LLM Messages  │
│ (~8k tokens)        │
└─────────────────────┘
```

**自适应压缩（Adaptive condensation）：**

```python
# Pseudocode
def agent_step(state):
    view = state.view  # Get filtered events
    
    while True:
        result = condenser.condensed_history(state)
        
        if isinstance(result, Condensation):
            # Condensation needed - return action
            return result.action
        
        # Convert to messages
        messages = conversation_memory.process_events(
            result.events,
            max_message_chars=10_000
        )
        
        # Check token budget
        tokens = count_tokens(messages, model)
        
        if tokens < model.max_tokens * 0.8:
            # Safe - proceed with LLM call
            return llm.completion(messages)
        else:
            # Still too large - trigger condensation manually
            state.add_event(CondensationRequestAction())
            # Loop will condense on next iteration
```

---

## 与其他项目的对比

| Feature | OpenHands | PR-Agent | Aider | Continue | Sweep |
|---------|-----------|----------|-------|----------|-------|
| **Primary Strategy** | LLM summarization | Dynamic context extension | Repo map (tree-sitter) | Provider-based | Patch grouping |
| **Token Limit Handling** | Multi-stage pipeline | Fit-to-budget selection | PageRank ranking | User-configurable | Clustering |
| **Compression Trigger** | Event count > threshold | Token count > limit | Lazy loading | No auto-compression | Per review group |
| **Summary Storage** | In event stream | N/A (ephemeral) | Repo map cache | N/A | Review metadata |
| **Task Awareness** | ✅ Structured summary | ❌ Stateless | ⚠️ Implicit (file focus) | ❌ Stateless | ✅ Task tracking |
| **Long Sessions** | ✅ Designed for it | ❌ Single-shot | ⚠️ Session-based | ⚠️ Session-based | ❌ Single PR |
| **Vision Support** | ✅ Screenshot compression | ❌ | ❌ | ⚠️ Optional | ❌ |

**关键差异点：**

### OpenHands vs. Aider

**Aider：**
- 使用 **repo map**（符号树）- 规模基本固定，不随历史增长
- 以 PageRank（引用关系）给符号排序
- 不压缩 events，而是按需选择/引入文件内容

**OpenHands：**
- 使用 **event summary** - 对执行历史做压缩
- 可以跨天保持对话连贯
- 明确追踪任务状态（task state）

**更适合使用 Aider 的场景：**大型仓库的代码导航与定位  
**更适合使用 OpenHands 的场景：**长流程、多步骤、需要保持 state 的开发任务

---

### OpenHands vs. PR-Agent

**PR-Agent：**
- **Dynamic context extension** - 扩展 diff hunk，补齐上下文行
- **Fit-to-budget** - 按重要性排序内容，塞进 token 上限
- 无状态 - 每次 review 基本独立

**OpenHands：**
- **Event summarization** - 压缩“历史”而不是只筛选“当前输入”
- **有状态** - 可跨会话维持上下文
- 任务感知的 summary 有助于长期一致性

**更适合使用 PR-Agent 的场景：**一次性分析（PR review、issue 分析）  
**更适合使用 OpenHands 的场景：**交互式调试、多步骤开发

---

### OpenHands vs. Sweep

**Sweep：**
- **Patch grouping** - 按语义相似性聚类文件变更
- **Multi-pass review** - 分组 review，再聚合/投票
- 主要是“分治”，不是压缩历史

**OpenHands：**
- **Event compression** - 压缩所有类型的历史（不仅是 diff）
- **Single agent** - 更偏单线程对话
- 更通用（不限于 code review）

**相似点：**都使用结构化 summary  
**差异点：**Sweep 按 review 组总结；OpenHands 按时间窗口总结

---

### OpenHands 的独特特性

1. **summary 作为事件流的一等公民**：summary 是事件，不只是提示词技巧
2. **Condenser pipeline**：可组合的压缩策略
3. **Unhandled condensation requests**：agent 可以显式请求压缩
4. **元数据跟踪**：丰富的诊断信息（压缩了什么、为何压缩）
5. **面向 vision 的压缩**：针对截图的专用处理

---

## 建议

### 面向 AI Review 服务：借鉴 OpenHands 的模式

**建议 1：实现事件驱动架构（Event-Based Architecture）**

```python
@dataclass
class ReviewEvent:
    id: int
    timestamp: datetime
    type: str  # "action", "observation", "summary"
    content: Any

class ReviewHistory:
    events: list[ReviewEvent]
    
    def add_event(self, event: ReviewEvent):
        self.events.append(event)
    
    def get_view(self) -> list[ReviewEvent]:
        """Filter events, respecting condensation markers."""
        return [e for e in self.events if not self._is_forgotten(e)]
```

**原因：**事件化历史比“裸消息数组”更易于压缩、重放与调试。

---

**建议 2：多轮 review 使用 LLM 总结**

**场景：**一个大 PR（50+ 文件）

```python
class ReviewCondenser:
    def summarize_review_batch(
        self, 
        files: list[str], 
        reviews: list[ReviewResult]
    ) -> str:
        prompt = """Summarize these code reviews:
        
        USER_CONTEXT: {user requirements}
        COMPLETED: {files reviewed so far}
        PENDING: {remaining files}
        KEY_ISSUES: {critical findings across all reviews}
        PATTERNS: {recurring problems}
        """
        
        for file, review in zip(files, reviews):
            prompt += f"<REVIEW file={file}>\n{review}\n</REVIEW>\n"
        
        return llm.complete(prompt)
```

**用法：**
- Review 文件 1-10 → 生成 review
- 总结 1-10 的 review → 得到 summary A
- Review 文件 11-20 → 生成 review（在上下文里带上 summary A）
- 再总结全部 → 得到最终 summary
- 展示最终 summary + 每文件细节

**收益：**token 使用随 PR 大小增长更“可控”（趋近常量）。

---

**建议 3：实现 CondenserPipeline**

```python
class ReviewCondenserPipeline:
    def __init__(self):
        self.stages = [
            TruncateLargeFilesCondenser(max_lines=500),
            GroupSimilarFilesCondenser(),  # Cluster by directory/language
            SummarizeOldReviewsCondenser(llm, keep_recent=10),
        ]
    
    def condense(self, review_history: ReviewHistory) -> ReviewHistory:
        current = review_history
        for stage in self.stages:
            current = stage.process(current)
        return current
```

**优势：**灵活、可测试、可组合。

---

**建议 4：在 summary 中追踪任务状态**

**借鉴 OpenHands 的结构化 summary 模板：**

```python
summary_template = """
REVIEW_CONTEXT: {what user asked for}
COMPLETED_FILES: {list of reviewed files with status}
PENDING_FILES: {remaining files}
CRITICAL_ISSUES: {blocking problems found}
SUGGESTIONS: {improvement recommendations}
CODE_PATTERNS: {observed patterns - good and bad}
"""
```

**存入事件流：**

```python
class ReviewSummaryEvent(ReviewEvent):
    type = "summary"
    summarized_events: list[int]  # Which events this summarizes
    template_data: dict[str, Any]  # Structured data
```

**下一批 review：**
- 加载最近的 `ReviewSummaryEvent`
- 抽取 `CRITICAL_ISSUES` 与 `CODE_PATTERNS`
- 放入上下文，用于跨批次的一致性

---

**建议 5：实现自适应压缩（Adaptive Condensation）**

```python
class AdaptiveReviewService:
    def review_pr(self, pr_url: str):
        context = self.load_context(pr_url)
        
        while True:
            # Check token budget
            estimated_tokens = self.estimate_tokens(context)
            
            if estimated_tokens > self.token_limit * 0.8:
                # Compress
                context = self.condenser.condense(context)
            else:
                break
        
        # Proceed with review
        return self.llm.review(context)
```

---

### 实施阶段（Implementation Phases）

**Phase 1：基础事件存储（Week 1）**

```python
class ReviewEventStore:
    def __init__(self):
        self.events: list[ReviewEvent] = []
    
    def add_action(self, action_type: str, data: dict):
        event = ReviewEvent(
            id=len(self.events),
            type="action",
            content={"action": action_type, **data}
        )
        self.events.append(event)
    
    def add_observation(self, obs_type: str, data: dict):
        event = ReviewEvent(
            id=len(self.events),
            type="observation",
            content={"observation": obs_type, **data}
        )
        self.events.append(event)
```

**Phase 2：简单压缩（Week 2）**

```python
class TruncationCondenser:
    def condense(self, events: list[ReviewEvent], keep_recent: int = 20):
        if len(events) <= keep_recent:
            return events
        
        # Keep first (system/user request) + recent
        return events[:2] + events[-keep_recent:]
```

**Phase 3：LLM 总结（Week 3）**

```python
class LLMReviewCondenser:
    def condense(self, events: list[ReviewEvent]):
        if len(events) < 50:
            return events  # No need
        
        # Summarize middle events
        to_summarize = events[2:-20]
        summary = self.llm.summarize(to_summarize)
        
        return events[:2] + [SummaryEvent(summary)] + events[-20:]
```

**Phase 4：流水线集成（Week 4）**

```python
condenser = CondenserPipeline([
    LargeFileCondenser(max_lines=300),
    LLMReviewCondenser(llm, keep_recent=20),
])

condensed = condenser.condense(review_history.events)
```

---

### 推荐技术栈（Recommended Tech Stack）

**事件存储：**
- **Pydantic** - 事件 schema + 校验
- **SQLite** 或 **Redis** - 持久化事件

**总结：**
- **LiteLLM** - 统一 LLM 接口（与 OpenHands 一致）
- **tiktoken** - token 计数

**压缩：**
- **zstandard** - 存储前压缩大 observation
- **msgpack** - 高效序列化 events

**指标：**
- 压缩比：`original_events / final_events`
- token 节省：`original_tokens - compressed_tokens`
- summary 质量：用户反馈（关键问题是否被保留）

---

### 测试策略（Testing Strategy）

**单元测试：**
- `View.from_events()` 能正确过滤 forgotten events
- Condensers 在正确的阈值触发
- summary 能保留对任务关键的信息

**集成测试：**
- 全流水线：events → condense → format → LLM
- token 预算约束（绝不超过上限）
- 长会话仿真（1000+ events）

**回归测试：**
- 保存曾引发问题的 event 序列
- 通过 condenser pipeline 回放
- 验证关键事实不丢失

---

**交叉参考：**
- [agentic-review-context-building.md](./agentic-review-context-building.md#对比与设计模式) - 上下文构建对比
- [agentic-review-evidence-agent.md](./agentic-review-evidence-agent.md#取证收集的设计模式) - 取证流水线模式
- [reading-plan-openhands.md](./reading-plan-openhands.md) - 详细代码阅读指南
