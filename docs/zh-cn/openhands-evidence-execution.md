# OpenHands 证据收集与 Agent 执行分析（Evidence Collection & Agent Execution Analysis）

*来源：OpenHands @ 5f958ab（2026-02-12）*  
*仓库：../../third_party/agentic-review-sources/openhands*

## 目录

1. [概述](#概述)
2. [Agent 状态管理](#agent-状态管理)
3. [Action 与 Observation 事件](#action-与-observation-事件)
4. [Agent 控制循环](#agent-控制循环)
5. [工具执行系统](#工具执行系统)
6. [错误处理与恢复](#错误处理与恢复)
7. [与其他项目的对比](#与其他项目的对比)
8. [对 AI Review 服务的建议](#对-ai-review-服务的建议)

---

## 概述

OpenHands 使用**结构化的事件驱动架构（event-driven architecture）**来管理 agent 的执行状态，并收集 actions/observations 的证据（evidence）。与许多仅追踪 LLM 消息的传统 agent 系统不同，OpenHands 将每一次交互都建模为**带类型的事件（typed events）**，并让这些事件在一个**事件流（event stream）**中持续流动，从而形成一条完整的审计轨迹（audit trail），用来解释 agent 的行为。

### 关键概念

**事件驱动的执行模型：**
- 所有 agent 交互都被建模为 **Action** 与 **Observation** 事件
- 事件通过中心化的 **EventStream** 流转，以支持持久化与重放（replay）
- 通过事件历史重建状态（event sourcing 模式）
- 支持多 agent 委派（delegation），并用层级化状态追踪（hierarchical state tracking）管理上下文边界

**把“状态”当作证据：**
- `State` 对象捕获完整执行上下文：迭代次数、指标、历史、委派层级等
- 使用 pickle 做序列化/反序列化，实现会话持久化
- 基于事件历史的惰性 view 构建（用 checksum 做缓存）
- 区分全局（任务级）与局部（子任务级）的指标追踪

**Action / Observation 成对出现：**
- Action 表示 agent 意图（`CmdRunAction`, `FileEditAction`, `MessageAction` 等）
- Observation 记录环境响应（`CmdOutputObservation`, `ErrorObservation` 等）
- 对危险操作提供安全风险评估与确认模式（confirmation mode）
- 基于 Pydantic dataclasses 的类型安全事件处理

**控制循环架构：**
- `AgentController` 负责编排执行：迭代上限、预算追踪、错误恢复
- `Agent.step()` 基于当前 `State` 决定下一步 Action
- Runtime 执行动作并产出 Observation
- 周期持续，直到 `AgentFinishAction` 或触发错误/限制条件

### 为什么这对 AI Code Review 很重要

OpenHands 的证据收集架构对 PR Review 工作流很有参考价值，原因包括：

1. **完整审计轨迹**：每一次工具执行、文件读取以及关键推进行为都被记录成带类型的事件——这对“向开发者解释审查结论”非常关键
2. **会话持久化**：状态可序列化，意味着审查可以中途暂停并在之后恢复（适用于 multi-pass review）
3. **多 agent 协作**：委派架构可以直接映射到专项审查 agent（安全/风格/逻辑/测试等）
4. **错误恢复**：结构化错误处理 + 重试逻辑，能降低“短暂异常导致整次审查失败”的概率
5. **指标追踪**：内置 LLM 成本/token 追踪，便于在大规模 PR 批处理时做预算管理

**源码参考：**
- 状态管理：`openhands/controller/state/state.py`
- 事件类型：`openhands/events/action/`, `openhands/events/observation/`
- 控制循环：`openhands/controller/agent_controller.py`, `openhands/controller/agent.py`

**架构备注：**  
本文分析的代码来自 OpenHands V0（legacy 系统，计划于 2026 年 4 月移除）。V1 已迁移到 [Software Agent SDK](https://github.com/OpenHands/software-agent-sdk)，但 V0 仍展示了大量已被验证的“agent 证据收集”模式。

---

## Agent 状态管理

OpenHands 使用一个完整的 `State` dataclass 来追踪跨会话的执行上下文。与只维护对话历史的简化系统相比，OpenHands 的 State 还会记录：

### State 结构

**来源：**`openhands/controller/state/state.py:48-121`

```python
@dataclass
class State:
    # Session management
    session_id: str = ''
    user_id: str | None = None
    
    # Control flags (iteration limits, budget limits)
    iteration_flag: IterationControlFlag = field(
        default_factory=lambda: IterationControlFlag(
            limit_increase_amount=100, current_value=0, max_value=100
        )
    )
    budget_flag: BudgetControlFlag | None = None
    
    # Event history and I/O
    history: list[Event] = field(default_factory=list)
    inputs: dict = field(default_factory=dict)
    outputs: dict = field(default_factory=dict)
    
    # Execution state tracking
    agent_state: AgentState = AgentState.LOADING  # LOADING, RUNNING, PAUSED, FINISHED, ERROR, etc.
    resume_state: AgentState | None = None
    
    # Multi-agent delegation tracking
    delegate_level: int = 0  # Root agent = 0, each delegate increments
    start_id: int = -1  # Range of events in history
    end_id: int = -1
    parent_metrics_snapshot: Metrics | None = None
    parent_iteration: int = 100
    
    # Metrics and error tracking
    metrics: Metrics = field(default_factory=Metrics)
    last_error: str = ''
    extra_data: dict[str, Any] = field(default_factory=dict)
    
    # Conversation stats (tracks token usage, condensation events)
    conversation_stats: ConversationStats | None = None
```

**关键特性：**

1. **迭代与预算控制标志（Control Flags）：**
   - `iteration_flag`：追踪当前迭代次数与最大允许值，并支持动态增加上限
   - `budget_flag`：可选的美元预算上限（避免 LLM 成本失控）
   - 当 agent 因限制触发 ERROR 时，用户可以选择提升限制以继续

2. **多 agent 委派：**
   - `delegate_level`：追踪委派层级深度（root=0，每次委派 +1）
   - `parent_metrics_snapshot`：委派前快照父 agent 的 LLM 指标，用于成本归因
   - `parent_iteration`：保存父 agent 的迭代计数，用于计算局部/全局步数

3. **事件溯源（Event Sourcing）架构：**
   - `history`：所有 Action/Observation 事件的列表
   - 通过回放 `start_id` 到 `end_id` 的事件序列来重建状态
   - 事件范围（event ranges）使多 agent 隔离更高效（delegate 只看到自己的事件切片）

### State 持久化

**序列化：**`openhands/controller/state/state.py:126-173`

OpenHands 使用 **pickle + base64** 做状态序列化，从而支持会话暂停/恢复：

```python
def save_to_session(self, sid: str, file_store: FileStore, user_id: str | None) -> None:
    conversation_stats = self.conversation_stats
    self.conversation_stats = None  # Don't persist ConversationStats, it handles itself
    
    pickled = pickle.dumps(self)
    encoded = base64.b64encode(pickled).decode('utf-8')
    file_store.write(get_conversation_agent_state_filename(sid, user_id), encoded)
    
    self.conversation_stats = conversation_stats  # Restore reference
```

**状态恢复：**

```python
@staticmethod
def restore_from_session(sid: str, file_store: FileStore, user_id: str | None = None) -> 'State':
    encoded = file_store.read(get_conversation_agent_state_filename(sid, user_id))
    pickled = base64.b64decode(encoded)
    state = pickle.loads(pickled)
    
    # Update state for resumption
    if state.agent_state in RESUMABLE_STATES:
        state.resume_state = state.agent_state
    else:
        state.resume_state = None
    state.agent_state = AgentState.LOADING  # First state after restore
    return state
```

**历史重建：**history 字段不会被 pickle（在 `__getstate__` 中清空）。恢复后，history 会通过 event stream 按保存的 `start_id`/`end_id` 范围重建。

### 惰性 View 构建（Lazy View Construction）

**来源：**`openhands/controller/state/state.py:299-315`

State 提供一个惰性的 `view` 属性：按需构建 condensed event view，并用缓存避免重复计算：

```python
@property
def view(self) -> View:
    # Compute checksum from history to detect changes
    history_checksum = len(self.history)
    old_history_checksum = getattr(self, '_history_checksum', -1)
    
    # Re-create view only if history changed
    if history_checksum != old_history_checksum:
        self._history_checksum = history_checksum
        self._view = View.from_events(self.history)
    
    return self._view
```

这样可以避免每次访问 state 都重建 View 的开销，同时在事件新增时仍能保持数据新鲜。

### 状态迁移（State Transitions）

**来源：**`openhands/controller/agent_controller.py:700-760`

`AgentController` 使用生命周期 hooks 管理状态迁移：

```python
async def set_agent_state_to(self, new_state: AgentState) -> None:
    if new_state == self.state.agent_state:
        return
    
    old_state = self.state.agent_state
    self.state.agent_state = new_state
    
    # Reset pending actions on terminal states
    if new_state in (AgentState.STOPPED, AgentState.ERROR):
        self._reset()
    
    # Allow user to increase limits when recovering from ERROR
    if old_state == AgentState.ERROR and new_state == AgentState.RUNNING:
        self.state_tracker.maybe_increase_control_flags_limits(self.headless_mode)
    
    # Emit state change event to event stream
    self.event_stream.add_event(
        AgentStateChangedObservation('', self.state.agent_state, reason),
        EventSource.ENVIRONMENT
    )
    
    # Persist state on every transition
    self.save_state()
```

**AgentState 枚举值：**
- `LOADING`：创建/恢复后的初始状态
- `RUNNING`：执行中
- `PAUSED`：暂停（用户触发）
- `AWAITING_USER_INPUT`：等待用户输入
- `AWAITING_USER_CONFIRMATION`：等待用户确认风险操作
- `USER_CONFIRMED`：用户已同意
- `USER_REJECTED`：用户已拒绝
- `FINISHED`：成功完成（`AgentFinishAction`）
- `REJECTED`：显式拒绝任务（`AgentRejectAction`）
- `ERROR`：不可恢复错误或超过限制
- `STOPPED`：用户停止

### 与 PR Review 工作流的关联

OpenHands 的状态管理模式可以直接映射到 PR Review 场景：

1. **会话持久化（Session Persistence）：**多阶段 PR 审查（初扫 → 深入分析 → 修复建议）可以在 LLM 调用间暂停/恢复
2. **委派层级（Delegation Hierarchies）：**专项审查 agent（安全、测试、逻辑等）维持隔离的状态切片，父 agent 负责聚合结果
3. **预算控制（Budget Control）：**对生产级 review 服务至关重要，避免大/复杂 PR 导致成本失控
4. **指标追踪（Metrics Tracking）：**内置的成本归因（global vs local）有助于按 PR 计费与优化
5. **事件溯源（Event Sourcing）：**完整的审查决策审计轨迹便于复现与调试审查逻辑

---

## Action 与 Observation 事件

OpenHands 将所有 agent 交互表示为**带类型的事件（typed events）**，并让它们在中心化 event stream 中流动。这会形成一条结构化的证据链：agent 尝试了什么动作、环境返回了什么响应。

### 事件层级（Event Hierarchy）

**基类：**`openhands/events/action/action.py`, `openhands/events/observation/observation.py`

```python
# All actions inherit from this base
@dataclass
class Action(Event):
    runnable: ClassVar[bool] = False  # Can this action be executed by runtime?
    confirmation_state: ActionConfirmationStatus = AWAITING_CONFIRMATION
    security_risk: ActionSecurityRisk = UNKNOWN  # Risk level for confirmation mode
```

```python
# All observations inherit from this base
@dataclass
class Observation(Event):
    content: str  # May be truncated for large observations
```

### 核心 Action 类型

**1. 命令执行：**`openhands/events/action/commands.py`

```python
@dataclass
class CmdRunAction(Action):
    command: str  # Shell command to execute
    is_input: bool = False  # Input to running process vs new command
    thought: str = ''
    blocking: bool = False  # Wait for completion with timeout
    is_static: bool = False  # Run in separate process (non-interactive)
    cwd: str | None = None  # Working directory for static commands
    hidden: bool = False  # Skip LLM/event stream (for internal commands)
    runnable: ClassVar[bool] = True
    
@dataclass
class IPythonRunCellAction(Action):
    code: str  # Python code to execute in IPython kernel
    thought: str = ''
    include_extra: bool = True  # Include CWD & interpreter info
    kernel_init_code: str = ''  # Code to run if kernel restarts
    runnable: ClassVar[bool] = True
```

**2. 文件操作：**`openhands/events/action/files.py`

```python
@dataclass
class FileReadAction(Action):
    path: str
    start: int = 0  # Line range for partial reads
    end: int = -1
    thought: str = ''
    view_range: list[int] | None = None  # For ACI mode
    runnable: ClassVar[bool] = True

@dataclass
class FileEditAction(Action):
    path: str
    # Two modes: LLM-based editing vs OH_ACI tool-based editing
    impl_source: FileEditSource = FileEditSource.OH_ACI
    
    # LLM-based editing:
    content: str = ''
    start: int = 1
    end: int = -1
    
    # OH_ACI tool-based editing:
    command: str = ''  # view, create, str_replace, insert, undo_edit
    file_text: str | None = None  # For create command
    old_str: str | None = None  # For str_replace
    new_str: str | None = None  # For str_replace, insert
    insert_line: int | None = None  # For insert
    
    runnable: ClassVar[bool] = True
```

**3. Agent 控制相关 Action：**

```python
@dataclass
class AgentFinishAction(Action):
    """Signals task completion."""
    outputs: dict = field(default_factory=dict)  # Results of the task
    thought: str = ''

@dataclass
class AgentDelegateAction(Action):
    """Delegates subtask to another agent."""
    agent: str  # Name of delegate agent class
    inputs: dict = field(default_factory=dict)  # Task description, context
    thought: str = ''

@dataclass
class MessageAction(Action):
    """LLM message (from agent to user or vice versa)."""
    content: str
    image_urls: list[str] | None = None  # Vision support
    wait_for_response: bool = False  # Set AWAITING_USER_INPUT state
```

### 核心 Observation 类型

**1. 命令输出：**`openhands/events/observation/commands.py:92-232`

```python
@dataclass
class CmdOutputObservation(Observation):
    command: str  # The executed command
    observation: str = ObservationType.RUN
    metadata: CmdOutputMetadata = field(default_factory=CmdOutputMetadata)
    hidden: bool = False
    
    # Metadata includes:
    #   - exit_code: int
    #   - pid: int
    #   - username, hostname, working_dir: str
    #   - py_interpreter_path: str
    #   - prefix/suffix: str (for wrapping output)
```

**关键能力：**从 PS1 提示符注入中提取 metadata。OpenHands 会修改 shell prompt，在每次命令执行后输出一段 JSON metadata：

```python
CMD_OUTPUT_PS1_BEGIN = '\n###PS1JSON###\n'
CMD_OUTPUT_PS1_END = '\n###PS1END###'

@classmethod
def to_ps1_prompt(cls) -> str:
    """Generate PS1 prompt that emits metadata."""
    prompt = CMD_OUTPUT_PS1_BEGIN
    json_str = json.dumps({
        'pid': '$!',
        'exit_code': '$?',
        'username': r'\u',
        'hostname': r'\h',
        'working_dir': r'$(pwd)',
        'py_interpreter_path': r'$(which python 2>/dev/null || echo "")',
    }, indent=2)
    prompt += json_str.replace('"', r'\"')
    prompt += CMD_OUTPUT_PS1_END + '\n'
    return prompt
```

这能让系统在不复杂包裹 shell 的情况下，可靠得到 exit code 与环境信息。

**输出截断：**内容会自动截断到 `MAX_CMD_OUTPUT_SIZE`（30,000 chars），避免超大输出堵塞 event stream 与 LLM 上下文。

**2. 文件操作相关 Observation：**`openhands/events/observation/files.py`

```python
@dataclass
class FileReadObservation(Observation):
    path: str
    observation: str = ObservationType.READ
    # content inherited from Observation base
    
@dataclass
class FileEditObservation(Observation):
    path: str = ''
    prev_exist: bool = False  # Did file exist before edit?
    old_content: str | None = None
    new_content: str | None = None
    diff: str | None = None  # Git diff (OH_ACI mode)
    _diff_cache: str | None = None  # Cached diff visualization (LLM mode)
    
    def get_edit_groups(self, n_context_lines: int = 2) -> list[dict[str, list[str]]]:
        """Get structured before/after edit hunks using SequenceMatcher."""
        # Returns list of {'before_edits': [...], 'after_edits': [...]}
        
    def visualize_diff(self, n_context_lines: int = 2, change_applied: bool = True) -> str:
        """Generate human-readable diff visualization with context lines."""
```

**Diff 可视化：**`FileEditObservation` 会惰性计算并缓存 diff 视图（给 LLM 消费），展示带行号与变更标记（`-`/`+`）的 before/after hunks。

**3. Error 与 Delegate 相关 Observation：**

```python
@dataclass
class ErrorObservation(Observation):
    """Captures errors during action execution."""
    error_id: str = ''  # Categorized error identifier
    
@dataclass
class AgentDelegateObservation(Observation):
    """Evidence from completed delegate execution."""
    outputs: dict  # Results returned by delegate
    content: str  # Delegate's final message
```

### 确认机制与安全（Confirmation & Security）

某些 action 在执行前需要用户确认（例如破坏性文件操作、风险 shell 命令）：

```python
class ActionConfirmationStatus(str, Enum):
    CONFIRMED = 'confirmed'
    REJECTED = 'rejected'
    AWAITING_CONFIRMATION = 'awaiting_confirmation'

class ActionSecurityRisk(int, Enum):
    UNKNOWN = -1
    LOW = 0
    MEDIUM = 1
    HIGH = 2
```

**安全分析流程：**`openhands/controller/agent_controller.py:224-258`

```python
async def _handle_security_analyzer(self, action: Action) -> None:
    if self.security_analyzer:
        action.security_risk = await self.security_analyzer.security_risk(action)
    else:
        # Fail-safe: treat all actions as UNKNOWN risk when no analyzer configured
        action.security_risk = ActionSecurityRisk.UNKNOWN
```

当 `confirmation_mode=True` 时，`HIGH` 或 `UNKNOWN` 风险的 action 会触发状态迁移到 `AWAITING_USER_CONFIRMATION`，执行暂停直到用户批准/拒绝。

### Event Stream 架构

所有事件都流经中心化的 **EventStream**，它提供：

1. **事件持久化（Event Persistence）：**把事件追加写入存储（例如本地文件、S3）
2. **事件 ID：**每个事件分配单调递增 ID，用于排序与因果追踪
3. **因果链接（Causality Links）：**Observation 引用触发它的 Action ID（`observation.cause = action.id`）
4. **检索与过滤：**`search_events(start_id, end_id, event_types)` 支持高效检索
5. **订阅（Subscriptions）：**订阅者（例如 `AgentController`）能在新事件到来时收到通知

**Event Sourcing 模式：**状态通过回放 event stream 重建，而不是依赖 snapshot。这带来：
- **时间旅行调试（Time-travel debugging）：**回放到某个 ID 复现状态
- **审计轨迹（Audit trails）：**完整历史便于解释 agent 行为
- **多 agent 隔离：**delegate 只看到自己的 `start_id`/`end_id` 范围

### 对 AI Code Review 的启发

OpenHands 的 Action/Observation 体系对 PR review 工具很有参考价值：

1. **结构化证据收集：**每次文件读取、AST 解析、linter 运行都能变成可查询的 typed Observation（比自由文本 LLM 消息更结构化）
2. **Diff 可视化：**`FileEditObservation` 的 diff 渲染逻辑可直接用于展示建议改动
3. **安全闸门（Security Gates）：**confirmation mode 能避免 agent 未经批准就 merge/push
4. **因果追踪：**将 review 评论（observations）与特定分析动作关联，提升可追溯性
5. **工具元数据：**PS1 注入展示了如何从外部工具提取结构化元数据（exit codes、working dirs 等）
6. **内容截断：**自动截断大输出避免在分析大 PR 时把上下文撑爆

---

## Agent 控制循环

OpenHands 通过 `AgentController` 协调一个事件驱动的控制循环。该循环遵循一种 reactive 模式：**Event → Should Step? → Agent.step() → Action → Runtime Execution → Observation → Repeat**。

### 控制循环架构

**来源：**`openhands/controller/agent_controller.py:408-504`

```
┌─────────────────────────────────────────────────────────────────┐
│                        Event Stream                              │
│  (Persistent storage of all Actions & Observations)             │
└────────────────┬────────────────────────────────────────────────┘
                 │
                 │ Event published
                 ▼
┌─────────────────────────────────────────────────────────────────┐
│              AgentController.on_event(event)                     │
│                                                                   │
│  1. Forward to delegate if active                                │
│  2. Add to state.history                                         │
│  3. Handle Action/Observation side effects                       │
│  4. Check should_step(event)?                                    │
└────────────────┬────────────────────────────────────────────────┘
                 │
                 │ should_step = True
                 ▼
┌─────────────────────────────────────────────────────────────────┐
│              AgentController._step()                             │
│                                                                   │
│  1. Check state == RUNNING? (else skip)                          │
│  2. Check no pending action? (else skip)                         │
│  3. Check iteration/budget limits                                │
│  4. Check stuck detection                                        │
│  5. Call agent.step(state) → Action                              │
│  6. Handle security analysis for runnable actions                │
│  7. Emit Action to event stream                                  │
└────────────────┬────────────────────────────────────────────────┘
                 │
                 │ Action emitted
                 ▼
┌─────────────────────────────────────────────────────────────────┐
│                    Runtime Executor                              │
│  (Executes CmdRunAction, FileEditAction, etc.)                   │
│                                                                   │
│  Returns Observation (CmdOutputObservation, ErrorObservation...) │
└────────────────┬────────────────────────────────────────────────┘
                 │
                 │ Observation emitted to event stream
                 │
                 └──────────► Loop continues
```

### 是否应该 step（Should Step Logic）

**来源：**`openhands/controller/agent_controller.py:414-438`

Controller 会基于输入事件决定是否推进一步：

```python
def should_step(self, event: Event) -> bool:
    # Delegate takes priority
    if self.delegate is not None:
        return False
    
    if isinstance(event, Action):
        # Step on user messages
        if isinstance(event, MessageAction) and event.source == EventSource.USER:
            return True
        # Step on delegation, condensation actions
        if isinstance(event, (AgentDelegateAction, CondensationAction, CondensationRequestAction)):
            return True
        return False
    
    if isinstance(event, Observation):
        # Skip null observations and state changes
        if isinstance(event, (NullObservation, AgentStateChangedObservation)):
            return False
        # Step on all other observations (CmdOutputObservation, ErrorObservation, etc.)
        return True
    
    return False
```

**要点：**agent 的 step 是**反应式（reactive）**的。只有在这些情况下才会调用 `step()`：
1. 用户发送消息
2. 收到 observation（命令输出、文件读取结果、错误等）
3. 出现特殊控制 action（委派、压缩等）

这能保证 agent 不会无意义空转，而是等待环境反馈。

### 核心 step 执行

**来源：**`openhands/controller/agent_controller.py:870-1020`

```python
async def _step(self) -> None:
    # Guard: only step if RUNNING
    if self.get_agent_state() != AgentState.RUNNING:
        return
    
    # Guard: don't step if action pending execution
    if self._pending_action:
        return
    
    # Check control limits (iteration flag, budget flag)
    self.state_tracker.sync_budget_flag_with_metrics()
    if self.agent.config.enable_stuck_detection and self._is_stuck():
        await self._react_to_exception(AgentStuckInLoopError('Agent got stuck in a loop'))
        return
    
    try:
        self.state_tracker.run_control_flags()  # Raises exception if limits exceeded
    except Exception as e:
        await self._react_to_exception(e)
        return
    
    # Get next action from agent (or replay if in replay mode)
    if self._replay_manager.should_replay():
        action = self._replay_manager.step()  # Replay from saved trajectory
    else:
        try:
            action = self.agent.step(self.state)  # LLM generates action
            action._source = EventSource.AGENT
        except LLMContextWindowExceededError:
            # Request condensation if history too long
            if self.agent.config.enable_history_truncation:
                self.event_stream.add_event(CondensationRequestAction(), EventSource.AGENT)
                return
            else:
                raise
        except (LLMMalformedActionError, LLMNoActionError, ...) as e:
            # Emit error observation and let agent recover
            self.event_stream.add_event(ErrorObservation(content=str(e)), EventSource.AGENT)
            return
    
    # Handle security confirmation for runnable actions
    if action.runnable and self.state.confirmation_mode:
        await self._handle_security_analyzer(action)
        if action.security_risk == ActionSecurityRisk.HIGH:
            await self.set_agent_state_to(AgentState.AWAITING_USER_CONFIRMATION)
    
    # Mark as pending if runnable (waiting for runtime execution)
    if action.runnable:
        self._pending_action = action
    
    # Emit action to event stream
    self.event_stream.add_event(action, action._source)
```

**Pending Action 机制：**当 action 是 `runnable`（需要 runtime 执行）时，会被标记为 `_pending_action`。Controller 在收到带匹配 `cause` 的 observation 之前不会继续 step，从而避免 runtime 还没回包时 agent 又生成下一条 action。

---

## 工具执行系统

OpenHands 将**动作生成（LLM 驱动）**与**动作执行（runtime 环境）**解耦。这种拆分有助于实现沙箱隔离、重试逻辑与 observation 收集。

### Runtime 架构

**目录：**`openhands/runtime/`

OpenHands 支持多种 runtime 实现：
- **Docker Runtime：**在隔离的 Docker 容器中执行 action
- **Modal Runtime：**在 Modal serverless functions 中执行
- **E2B Runtime：**使用 E2B sandbox 做代码执行
- **Local Runtime：**直接在宿主机执行（仅开发使用）

所有 runtime 实现同一套接口：执行 runnable actions 并返回 observations。

### Action 执行流程

```
┌──────────────────────────────────────────────────────────────────┐
│  AgentController emits runnable Action to EventStream            │
│  (CmdRunAction, FileEditAction, IPythonRunCellAction, etc.)      │
└────────────────┬─────────────────────────────────────────────────┘
                 │
                 │ Event stream subscriber (Runtime)
                 ▼
┌──────────────────────────────────────────────────────────────────┐
│                    Runtime.execute_action()                       │
│                                                                    │
│  Route to specific executor:                                      │
│  • CmdRunAction → run_shell_command()                            │
│  • FileEditAction → apply_file_edit()                            │
│  • IPythonRunCellAction → run_ipython_cell()                     │
│  • FileReadAction → read_file()                                  │
└────────────────┬─────────────────────────────────────────────────┘
                 │
                 │ Execute in sandbox
                 ▼
┌──────────────────────────────────────────────────────────────────┐
│              Sandbox Environment (Docker/Modal/E2B)              │
│                                                                    │
│  • Isolated filesystem                                            │
│  • Dedicated shell session (tmux)                                │
│  • IPython kernel for Python execution                           │
│  • Timeout enforcement                                            │
│  • Resource limits (CPU, memory, disk)                           │
└────────────────┬─────────────────────────────────────────────────┘
                 │
                 │ Capture output/result
                 ▼
┌──────────────────────────────────────────────────────────────────┐
│              Construct Observation                                │
│                                                                    │
│  • Extract stdout/stderr                                          │
│  • Parse exit code from PS1 metadata                             │
│  • Parse working directory, Python interpreter path              │
│  • Truncate output if > MAX_CMD_OUTPUT_SIZE                      │
│  • Set observation.cause = action.id (link action→obs)           │
└────────────────┬─────────────────────────────────────────────────┘
                 │
                 │ Emit to EventStream
                 ▼
┌──────────────────────────────────────────────────────────────────┐
│  AgentController receives Observation                             │
│  • Clears _pending_action                                        │
│  • should_step() returns True                                    │
│  • Loop continues                                                 │
└──────────────────────────────────────────────────────────────────┘
```

### Shell 命令执行

**CmdRunAction 执行：**

1. **tmux session 管理：**每个 agent 维护一条持久的 tmux session，用于保留 shell 状态（环境变量、工作目录、后台进程）

2. **PS1 metadata 注入：**执行命令前，runtime 注入自定义 PS1（见 `CmdOutputMetadata.to_ps1_prompt()`），让每次命令后输出 JSON metadata：
   ```bash
   # Custom PS1 output:
   ###PS1JSON###
   {
     "pid": "12345",
     "exit_code": "0",
     "username": "sandbox",
     "hostname": "openhands-runtime-abc123",
     "working_dir": "/workspace/myproject",
     "py_interpreter_path": "/usr/bin/python3.11"
   }
   ###PS1END###
   ```

3. **命令执行：**runtime 把命令发送到 tmux session 并捕获输出

4. **解析 metadata：**runtime 使用 regex（`CMD_OUTPUT_METADATA_PS1_REGEX`）提取 JSON metadata，把 metadata 片段从可见输出中移除，并填充到 `CmdOutputObservation.metadata`

5. **输出截断：**当输出超过 30K 字符，会被截断，避免上下文膨胀

**阻塞 vs 非阻塞命令：**
- **非阻塞（默认）：**命令在 tmux 中运行，agent 收到输出后继续
- **阻塞：**命令带 timeout 等待完成（常用于 `make build` 这类较慢操作）

### 文件操作执行

**FileEditAction 支持两种模式：**

1. **LLM 直接编辑（`impl_source=FileEditSource.LLM_BASED_EDIT`）：**
   - agent 指定 `path`, `content`, `start`, `end`（行范围）
   - runtime 读取文件，用 content 替换 [start:end]
   - 返回带 diff 可视化的 `FileEditObservation`

2. **OH_ACI 工具化编辑（`impl_source=FileEditSource.OH_ACI`）：**
   - agent 使用结构化命令：`create`, `str_replace`, `insert`, `undo_edit`
   - `str_replace`：查找精确 `old_str` 并替换为 `new_str`（受 Aider 启发）
   - `insert`：在 `insert_line` 后插入 `new_str`
   - `undo_edit`：撤销上一次编辑
   - 相比 LLM 直接按行号编辑更可靠（降低行号偏移/错位）

**FileReadAction 执行：**
- runtime 从 sandbox filesystem 读取文件
- 支持按 start/end 读取行范围
- 返回 `FileReadObservation`
- 大文件可能被截断

### IPython 执行

**IPythonRunCellAction 执行：**

1. **Kernel 管理：**每个 agent session 维护一个持久 IPython kernel
2. **执行代码：**把 code 提交给 kernel，捕获 output/errors/display data
3. **保留状态：**变量、imports、definitions 跨 cell 复用（类似 Jupyter）
4. **崩溃恢复：**kernel 崩溃后重启，并重新执行 `kernel_init_code`
5. **输出收集：**返回 stdout、stderr、执行结果与富展示输出（plots、HTML 等）

### 对 AI Code Review 的启发

OpenHands 的 runtime 架构展示了 PR review 工具的关键模式：

1. **沙箱执行（Sandboxed Execution）：**在隔离环境里跑 linter/tests/静态分析，降低恶意代码逃逸风险
2. **持久状态（Persistent State）：**保留 shell session 与 IPython kernel，便于多步分析（装依赖 → 跑测试 → 解析覆盖率）
3. **元数据提取：**PS1 注入能可靠提取结构化 metadata（exit codes、环境状态）
4. **超时约束：**避免 review job 被死循环/慢操作卡死
5. **输出管理：**自动截断防止大测试输出或编译日志撑爆上下文

---

## 错误处理与恢复

OpenHands 实现了多层错误处理，用于在 LLM 失败、runtime 错误、以及 agent 进入循环时尽量优雅地恢复。系统会区分：
- **可恢复错误（recoverable）：**发出 `ErrorObservation`，让 agent 自己调整并重试
- **终止性错误（terminal）：**把状态置为 `ERROR`，需要用户介入

### 错误分类（Error Classification）

**来源：**`openhands/controller/agent_controller.py:376-413`

```python
async def _step_with_exception_handling(self) -> None:
    try:
        await self._step()
    except Exception as e:
        # Classify exception type
        if isinstance(e, (
            Timeout, APIError, BadRequestError, NotFoundError,
            InternalServerError, AuthenticationError, RateLimitError,
            ContentPolicyViolationError, LLMContextWindowExceedError
        )):
            reported = e  # Report directly to user
        else:
            # Unknown exception - wrap with user-friendly message
            reported = RuntimeError(
                f'There was an unexpected error: {e.__class__.__name__}. '
                'You can refresh the page or ask the agent to try again.'
            )
        await self._react_to_exception(reported)
```

**错误类别：**

1. **LLM API 错误：**限流、鉴权失败、上下文窗口超限等 → 状态置为 ERROR，用户需介入
2. **LLM 解析错误：**action 格式错误、未返回 action、function call 校验失败 → 发出 `ErrorObservation`，让 agent 重试
3. **Runtime 错误：**命令执行失败、文件不存在、权限不足 → 发出 `ErrorObservation`，让 agent 自适应
4. **循环检测：**agent 卡在重复动作 → 提供恢复选项
5. **控制限制错误：**超出最大迭代或预算 → 状态置为 ERROR，并允许用户提升限制

### 可恢复错误处理（Recoverable Error Handling）

**LLM 解析错误：**`openhands/controller/agent_controller.py:930-950`

```python
try:
    action = self.agent.step(self.state)
    if action is None:
        raise LLMNoActionError('No action was returned')
except (
    LLMMalformedActionError,
    LLMNoActionError,
    LLMResponseError,
    FunctionCallValidationError,
    FunctionCallNotExistsError,
) as e:
    # Emit error as observation - agent sees it and can retry
    self.event_stream.add_event(
        ErrorObservation(content=str(e)),
        EventSource.AGENT
    )
    return  # Exit step, wait for next observation
```

**关键模式：**可恢复错误被写入为 `ErrorObservation`，下次 step 时 LLM 能读到错误信息并调整策略（例如修正 function call 参数）。

**上下文窗口超限：**`openhands/controller/agent_controller.py:951-976`

```python
except (ContextWindowExceededError, BadRequestError, OpenAIError) as e:
    error_str = str(e).lower()
    if 'context window exceeded' in error_str or 'prompt is too long' in error_str:
        if self.agent.config.enable_history_truncation:
            # Request condensation to shrink history
            self.event_stream.add_event(
                CondensationRequestAction(),
                EventSource.AGENT
            )
            return
        else:
            raise
    else:
        raise LLMContextWindowExceedError()
```

这会触发 memory condenser pipeline 对历史进行总结/压缩，然后再重试 LLM 调用。

### 循环检测与恢复（Loop Detection & Recovery）

**来源：**`openhands/controller/stuck.py`（`StuckDetector`）, `openhands/controller/agent_controller.py:1150-1210`

OpenHands 会检测 agent 是否在重复相同的动作模式（例如同一命令反复运行 3 次、同一文件反复编辑但没有进展）。

**恢复流程：**

```
Agent repeating actions
         │
         ▼
StuckDetector.is_stuck() returns True
         │
         ▼
attempt_loop_recovery()
         │
         ├─── CLI Mode: Pause agent, present recovery options
         │    1. Restart from before loop (truncate to loop_start_idx)
         │    2. Restart with last user message (replay task)
         │    3. Stop agent
         │
         └─── Web Mode: Automatic recovery (reset to AWAITING_USER_INPUT)
```

**恢复选项 1：截断到循环起点**

```python
async def _perform_loop_recovery(self, stuck_analysis: StuckAnalysis) -> None:
    recovery_point = stuck_analysis.loop_start_idx
    
    # Truncate state.history to recovery point
    self.state.history = self.state.history[:recovery_point]
    if self.state.history:
        self.state.end_id = self.state.history[-1].id
    
    # Set to AWAITING_USER_INPUT - let user provide new instruction
    await self.set_agent_state_to(AgentState.AWAITING_USER_INPUT)
```

这会把 agent 回退到循环开始前，同时保留更早的上下文。

**恢复选项 2：重放最后一条用户消息**

```python
async def _restart_with_last_user_message(self, stuck_analysis: StuckAnalysis) -> None:
    # Find last user message in history
    for event in reversed(self.state.history):
        if isinstance(event, MessageAction) and event.source == EventSource.USER:
            last_user_message = event
            break
    
    # Truncate to loop start
    await self._truncate_memory_to_point(stuck_analysis.loop_start_idx)
    
    # Re-inject user message to restart task with fresh perspective
    new_action = MessageAction(content=last_user_message.content)
    await self._handle_action(new_action)
```

这相当于让 agent 在同一任务上“带着更干净的近期上下文重新开始”。

### 控制限制恢复（Control Limit Recovery）

**来源：**`openhands/controller/agent_controller.py:700-760`

当 agent 触发迭代或预算限制时：

```python
async def set_agent_state_to(self, new_state: AgentState) -> None:
    old_state = self.state.agent_state
    self.state.agent_state = new_state
    
    # Allow user to increase limits when recovering from ERROR
    if old_state == AgentState.ERROR and new_state == AgentState.RUNNING:
        self.state_tracker.maybe_increase_control_flags_limits(self.headless_mode)
```

**提升限制流程：**

1. agent 达到最大迭代次数（例如 100 steps）→ `State = ERROR`
2. 用户点击 “Continue” 或发送新消息
3. controller 识别 `ERROR → RUNNING` 迁移
4. `maybe_increase_control_flags_limits()` 按 `limit_increase_amount`（默认 100）提升 `max_value`
5. agent 以扩大的预算继续执行

该机制允许复杂任务在不完整重启的情况下继续推进。

### Pending Action 清理（Pending Action Cleanup）

**来源：**`openhands/controller/agent_controller.py:640-682`

当 agent 停止（`ERROR` 或 `STOPPED`）时，未完成的 runnable actions 需要被正确“收口”：

```python
def _reset(self) -> None:
    # Close pending action with ErrorObservation
    if self._pending_action and hasattr(self._pending_action, 'tool_call_metadata'):
        # Check if observation already exists
        found_observation = any(
            isinstance(e, Observation) and 
            e.tool_call_metadata == self._pending_action.tool_call_metadata
            for e in self.state.history
        )
        
        if not found_observation:
            # Create error observation linked to pending action
            error_content = (
                ERROR_ACTION_NOT_EXECUTED_STOPPED if state == AgentState.STOPPED
                else ERROR_ACTION_NOT_EXECUTED_ERROR
            )
            obs = ErrorObservation(content=error_content)
            obs.tool_call_metadata = self._pending_action.tool_call_metadata
            obs._cause = self._pending_action.id
            self.event_stream.add_event(obs, EventSource.AGENT)
    
    self._pending_action = None
```

这样能保证“每个 action 都有对应 observation”（哪怕是错误），从而维护 action/observation 成对一致性——尤其对 function calling 这类严格序列非常重要。

### 对 AI Code Review 的启发

OpenHands 的错误处理对构建稳健的 PR review 系统很关键：

1. **优雅降级（Graceful Degradation）：**解析错误不会直接把 review 炸掉，而是变成 agent 的反馈信息
2. **避免循环浪费：**review agent 很可能卡在反复重跑失败测试或 linter
3. **上下文窗口管理：**历史过长时自动触发压缩（对多文件大 PR 很关键）
4. **预算控制：**防止无限重试导致成本失控
5. **审计轨迹完整性：**失败 action 也会写 `ErrorObservation`，形成完整证据
6. **恢复机制：**截断与重放允许在临时问题下继续 review，而不必全量重启

---

## 与其他项目的对比

OpenHands 的证据收集与执行架构，相比前文分析的项目，提供了一些独特能力。

### 特性对比矩阵

| 特性 | OpenHands | PR-Agent | Aider | Continue | Sweep |
|---------|-----------|----------|-------|----------|-------|
| **事件驱动架构** | ✅ 完整 event stream | ❌ 直接 LLM messages | ❌ 直接 tool calls | ⚠️ 部分（steps tracking） | ⚠️ 部分（GitHub events） |
| **带类型的 Action/Observation** | ✅ Pydantic dataclasses | ❌ 非结构化 | ❌ 基于 dict | ❌ 非结构化 | ⚠️ GitHub API 类型 |
| **事件持久化** | ✅ durable event stream | ❌ 仅内存 | ❌ 仅内存 | ❌ 仅内存 | ✅ 使用 GitHub 作为存储 |
| **状态序列化** | ✅ pickle + session files | ❌ 不支持 | ❌ 不支持 | ❌ 不支持 | ⚠️ 部分（GitHub state） |
| **多 agent 委派** | ✅ 层级化 delegates | ❌ 无 | ❌ 无 | ❌ 无 | ⚠️ 并行 agents（无层级） |
| **循环检测** | ✅ StuckDetector + recovery | ❌ 无 | ❌ 无 | ❌ 无 | ❌ 无 |
| **安全确认** | ✅ 基于风险等级 | ❌ 无 | ⚠️ 仅 CLI prompts | ❌ 无 | ❌ 无 |
| **迭代限制** | ✅ 动态 + 用户可提升 | ✅ 配置驱动 | ❌ 无 | ❌ 无 | ✅ 配置驱动 |
| **预算追踪** | ✅ 实时 LLM 成本 | ❌ 无 | ❌ 无 | ❌ 无 | ❌ 无 |
| **沙箱执行** | ✅ Docker/Modal/E2B | ❌ 直接执行 | ❌ 直接执行 | ❌ 直接执行 | ✅ Modal/E2B |
| **持久 shell 状态** | ✅ tmux sessions | ❌ 无 | ❌ 无 | ❌ 无 | ⚠️ 容器状态 |
| **元数据提取** | ✅ PS1 注入 | ❌ 无 | ❌ 无 | ❌ 无 | ❌ 无 |
| **上下文窗口恢复** | ✅ 自动压缩 | ❌ 手工重试 | ⚠️ 部分截断 | ❌ 失败 | ❌ 失败 |
| **回放/调试模式** | ✅ 轨迹回放 | ❌ 无 | ❌ 无 | ❌ 无 | ❌ 无 |

### 独特差异点（Unique Differentiators）

**1. 完整审计轨迹（Complete Audit Trail）**

OpenHands 是少数把每一次交互都捕获为“带类型 + 可持久化事件”的项目之一，这使得它可以：
- **时间旅行调试：**回放到任意点复现状态
- **因果分析：**每条 observation 都能追溯到触发它的 action
- **证据图谱：**可视化 agent 的决策树与工具使用轨迹

PR-Agent、Aider、Continue、Sweep 更偏向会话内跟踪，结束后信息往往难以复现（Sweep 部分借助 GitHub 留存）。

**2. 会话持久化与恢复（Session Persistence & Resumption）**

OpenHands 支持跨天/跨周 pause/resume：
- 序列化完整 state（指标、迭代计数、委派层级等）
- 从 session 文件恢复并从同一点继续
- 对长时间的代码分析任务尤其重要

多数其他项目需要“一次会话完成”。

**3. 层级化多 agent 委派（Hierarchical Multi-Agent Delegation）**

OpenHands 支持递归委派并隔离状态切片：
- 父 agent 将子任务委派给专用 agent（例如 `SecurityAgent`, `TestAgent`）
- delegate 在 `[parent.end_id+1, delegate.end_id]` 的事件范围内执行
- 父 agent 聚合结果后继续

Sweep 虽有并行 agent，但缺少严格的层级与切片隔离语义；其他项目多为单 agent。

**4. 带恢复的循环检测（Loop Detection with Recovery）**

OpenHands 会自动检测重复动作并提供恢复：
- 截断到循环前
- 重放最后用户消息
- 停止执行

这能减少无意义消耗；其他项目通常只有迭代上限，但缺少 loop awareness。

**5. 安全确认闸门（Security Confirmation Gates）**

OpenHands 会在执行前对每个 action 做风险评估：
- `SecurityAnalyzer` 评估命令/文件编辑
- `HIGH` 风险需要用户确认

Aider 有较基础的确认提示；其他项目通常缺少类似机制。

**6. 沙箱执行 + 状态保留（Sandboxed Execution with State Preservation）**

OpenHands 结合了**隔离（Docker/Modal/E2B）**与**状态保留（tmux session、IPython kernel）**：
- 第 1 次迭代安装的依赖，在第 50 次迭代仍然可用
- 后台进程（dev server、数据库）跨 action 保持存活
- 环境变量与工作目录也能持续

Sweep 有沙箱但弱状态保留；其他项目多直接在宿主环境跑。

**7. PS1 元数据注入（PS1 Metadata Injection）**

OpenHands 通过注入 PS1 提示符可靠提取 exit code、cwd、解释器路径，避免：
- 复杂 shell wrapper
- 依赖 `echo $?` 的脆弱解析
- 根本拿不到 exit code（常见于缺乏统一 runtime 的系统）

**8. 上下文窗口恢复（Context Window Recovery）**

当 LLM 触发 context window exceeded，OpenHands 会自动压缩历史并重试。其他项目往往：
- 直接报错，需要用户手工缩小范围
- 仅保留最近消息，容易丢早期关键信息
- 直接崩溃

### 从 OpenHands 得到的架构经验

**用于构建 AI Code Review 工具时：**

1. **Event Sourcing > Message History：**typed events 支持结构化查询（例如“最近 10 步发生了哪些文件编辑”），单纯 message 列表很难做到
2. **因果链接很关键：**action→observation 的链接有助于定位“某条审查结论从何而来”
3. **持久会话是刚需：**multi-pass review 需要 pause/resume，而非一次性完成
4. **安全闸门不可缺：**未经确认就自动执行代码变更风险极高
5. **循环检测减少浪费：**review agent 特别容易卡在重复尝试
6. **沙箱执行不可妥协：**在 review 服务端运行不受信 PR 代码必须隔离

---

## 对 AI Review 服务的建议

基于 OpenHands 在证据收集与 agent 执行上的成熟模式，下面给出一组可落地的建议，用于构建生产级 AI code review 服务。

### 建议 1：采用 Event Sourcing 构建可审计的 Review 轨迹

**来自 OpenHands 的模式：**所有 actions/observations 都是带类型事件，流入可持久化 event stream。

**应用到 PR Review：**

```python
# Define typed events for review workflow
@dataclass
class ReviewAction(Event):
    """Base class for review actions."""
    pr_number: int
    commit_sha: str
    
@dataclass
class AnalyzeFileAction(ReviewAction):
    """Request analysis of a specific file."""
    file_path: str
    analysis_type: str  # 'security', 'style', 'logic', 'tests'
    
@dataclass
class RunLinterAction(ReviewAction):
    """Execute linter on files."""
    linter: str  # 'eslint', 'pylint', 'mypy', etc.
    files: list[str]
    
@dataclass
class FileAnalysisObservation(Observation):
    """Results from file analysis."""
    file_path: str
    issues: list[dict]  # {'line': int, 'severity': str, 'message': str}
    metrics: dict  # complexity, coverage, etc.
    
@dataclass
class LinterOutputObservation(Observation):
    """Linter execution results."""
    linter: str
    exit_code: int
    findings: list[dict]
```

**收益：**
- 完整审计轨迹：例如“为什么 agent 标记了这个安全问题？”→ 能沿事件回溯
- 可复现：回放 events 以调试 review 决策
- 可分析：对 event stream 做统计（平均 review 时长、常见问题等）

**实现示例：**

```python
class ReviewEventStream:
    def __init__(self, pr_number: int, storage: EventStorage):
        self.pr_number = pr_number
        self.storage = storage  # PostgreSQL, S3, etc.
        self.subscribers: dict[str, Callable] = {}
    
    def add_event(self, event: Event, source: EventSource) -> int:
        event.id = self._get_next_id()
        event.timestamp = time.time()
        event.source = source
        
        # Persist to durable storage
        self.storage.append(self.pr_number, event)
        
        # Notify subscribers (e.g., review controller)
        for subscriber in self.subscribers.values():
            subscriber(event)
        
        return event.id
    
    def search_events(
        self,
        start_id: int = 0,
        event_types: list[type] | None = None
    ) -> list[Event]:
        return self.storage.query(
            pr_number=self.pr_number,
            start_id=start_id,
            event_types=event_types
        )
```

### 建议 2：实现沙箱化的工具执行（Sandboxed Tool Execution）

**来自 OpenHands 的模式：**runtime 在隔离容器（Docker/Modal/E2B）内执行 action，并通过 tmux 保留 shell 状态。

**应用到 PR Review：**

```python
class ReviewSandbox:
    """Isolated environment for executing review tools on PR code."""
    
    def __init__(self, pr_number: int, commit_sha: str):
        self.pr_number = pr_number
        self.commit_sha = commit_sha
        self.container_id = None
        self.session_id = None
    
    async def setup(self):
        """Create container and checkout PR code."""
        # Create Docker container with review tools pre-installed
        self.container_id = await docker.create_container(
            image='review-sandbox:latest',
            volumes={'/workspace': {'bind': '/workspace', 'mode': 'rw'}},
            mem_limit='4g',
            cpu_quota=200000  # 2 CPUs
        )
        
        # Start tmux session for persistent shell state
        await self.run_command('tmux new-session -d -s review')
        
        # Checkout PR code
        await self.run_command(f'gh pr checkout {self.pr_number}')
        await self.run_command(f'git checkout {self.commit_sha}')
        
        # Install dependencies
        await self.run_command('npm install || pip install -r requirements.txt || true')
    
    async def run_linter(self, linter: str, files: list[str]) -> LinterOutputObservation:
        """Execute linter in sandbox."""
        files_str = ' '.join(files)
        result = await self.run_command(f'{linter} {files_str}')
        
        return LinterOutputObservation(
            linter=linter,
            exit_code=result.exit_code,
            findings=self._parse_linter_output(linter, result.stdout),
            content=result.stdout
        )
    
    async def run_tests(self, test_command: str) -> CmdOutputObservation:
        """Run test suite in sandbox."""
        result = await self.run_command(test_command, timeout=600)
        return CmdOutputObservation(
            command=test_command,
            content=result.stdout,
            metadata={'exit_code': result.exit_code}
        )
    
    async def cleanup(self):
        """Destroy sandbox."""
        if self.container_id:
            await docker.remove_container(self.container_id, force=True)
```

**安全收益：**
- 恶意 PR 代码难以逃逸出 sandbox
- 资源限制能防止 DoS
- 不同 PR review 间环境互不污染

### 建议 3：为 Multi-pass Review 做状态持久化

**来自 OpenHands 的模式：**用 pickle 序列化 state，实现会话 pause/resume。

**应用到 PR Review：**

```python
@dataclass
class ReviewState:
    """Persistent state for PR review session."""
    pr_number: int
    commit_sha: str
    
    # Review Progress
    files_analyzed: set[str] = field(default_factory=set)
    issues_found: list[dict] = field(default_factory=list)
    tests_run: dict[str, bool] = field(default_factory=dict)  # {test_name: passed}
    
    # Agent State
    agent_state: AgentState = AgentState.LOADING
    current_phase: str = 'initial_scan'  # initial_scan, deep_analysis, fix_generation
    iteration: int = 0
    
    # Metrics
    metrics: Metrics = field(default_factory=Metrics)
    
    # Event Stream Pointers
    start_id: int = 0
    end_id: int = -1
    
    def save(self, storage: Storage, pr_number: int):
        """Serialize state to storage."""
        pickled = pickle.dumps(self)
        encoded = base64.b64encode(pickled).decode('utf-8')
        storage.write(f'review_state/{pr_number}.pkl', encoded)
    
    @staticmethod
    def restore(storage: Storage, pr_number: int) -> 'ReviewState':
        """Restore state from storage."""
        encoded = storage.read(f'review_state/{pr_number}.pkl')
        pickled = base64.b64decode(encoded)
        return pickle.loads(pickled)
```

**Multi-pass Review 工作流示例：**

1. **Phase 1：初扫（Fast Pass）**
   - 跑 linter、type checker、安全扫描
   - 收集 quick wins（风格违规、明显 bug）
   - Phase 1 后保存 state

2. **Phase 2：深入分析（Slow Pass）**
   - LLM 评审逻辑、架构、测试覆盖
   - 分析复杂模式
   - Phase 2 后保存 state

3. **Phase 3：生成修复建议**
   - LLM 为问题生成修复方案
   - 生成建议 commits
   - 保存最终结果 state

每个阶段都能独立 pause/resume，从而：
- PR 有新 commit 推送时可中断
- 失败后可从断点恢复而不必重跑昂贵分析
- 支持多 PR 批处理

### 建议 4：循环检测，避免无限分析

**来自 OpenHands 的模式：**`StuckDetector` 识别重复 action 模式并提供恢复。

**应用到 PR Review：**

```python
class ReviewLoopDetector:
    """Detect when review agent is stuck in analysis loops."""
    
    def __init__(self, max_file_reanalysis: int = 3):
        self.max_file_reanalysis = max_file_reanalysis
        self.file_analysis_counts: dict[str, int] = {}
        self.action_history: list[str] = []
    
    def record_action(self, action: ReviewAction):
        """Track action for loop detection."""
        if isinstance(action, AnalyzeFileAction):
            self.file_analysis_counts[action.file_path] = \
                self.file_analysis_counts.get(action.file_path, 0) + 1
        
        action_sig = f'{type(action).__name__}:{getattr(action, "file_path", "")}'
        self.action_history.append(action_sig)
    
    def is_stuck(self) -> tuple[bool, str]:
        """Check if agent is in a loop."""
        # Check file re-analysis loop
        for file_path, count in self.file_analysis_counts.items():
            if count >= self.max_file_reanalysis:
                return True, f'Re-analyzed {file_path} {count} times without progress'
        
        # Check action repetition loop
        if len(self.action_history) >= 10:
            recent = self.action_history[-10:]
            if len(set(recent)) <= 3:  # Only 3 unique actions in last 10
                return True, f'Repeating same actions: {set(recent)}'
        
        return False, ''
```

**恢复策略：**
- 停止当前分析 phase
- 切换到下一个 phase 或请求人工 review
- 记录 loop 事件以便调试 agent 推理

### 建议 5：预算追踪，实现成本控制

**来自 OpenHands 的模式：**实时追踪 LLM 成本，并通过预算上限与动态提升控制开销。

**应用到 PR Review：**

```python
@dataclass
class ReviewBudget:
    """Track LLM costs per PR review."""
    pr_number: int
    max_budget_usd: float = 5.0  # Max spend per PR
    accumulated_cost: float = 0.0
    
    # Token usage breakdown
    linter_analysis_tokens: int = 0
    security_analysis_tokens: int = 0
    logic_review_tokens: int = 0
    fix_generation_tokens: int = 0
    
    def check_budget(self) -> tuple[bool, str]:
        """Check if budget exceeded."""
        if self.accumulated_cost >= self.max_budget_usd:
            return False, f'Budget exceeded: ${self.accumulated_cost:.2f} / ${self.max_budget_usd:.2f}'
        
        remaining = self.max_budget_usd - self.accumulated_cost
        if remaining < 0.50:  # Less than $0.50 left
            return True, f'Warning: Only ${remaining:.2f} budget remaining'
        
        return True, f'Budget OK: ${self.accumulated_cost:.2f} / ${self.max_budget_usd:.2f}'
    
    def record_llm_call(self, phase: str, tokens_used: int, cost: float):
        """Record LLM usage."""
        self.accumulated_cost += cost
        
        # Track by phase for cost attribution
        if phase == 'linter_analysis':
            self.linter_analysis_tokens += tokens_used
        elif phase == 'security_analysis':
            self.security_analysis_tokens += tokens_used
        elif phase == 'logic_review':
            self.logic_review_tokens += tokens_used
        elif phase == 'fix_generation':
            self.fix_generation_tokens += tokens_used

class ReviewController:
    def __init__(self, pr_number: int, max_budget: float = 5.0):
        self.budget = ReviewBudget(pr_number, max_budget)
    
    async def step(self):
        """Execute review step with budget check."""
        # Check budget before expensive LLM call
        ok, message = self.budget.check_budget()
        if not ok:
            await self.set_state(AgentState.ERROR)
            raise BudgetExceededError(message)
        
        # Execute LLM-based analysis
        action = await self.agent.step(self.state)
        
        # Record cost
        self.budget.record_llm_call(
            phase=self.state.current_phase,
            tokens_used=action.llm_metrics.accumulated_token_usage.total_tokens,
            cost=action.llm_metrics.accumulated_cost
        )
```

**预算分配策略示例：**

| Review 阶段 | 预算占比 | 典型成本 | 目的 |
|--------------|----------|--------------|---------|
| Initial Scan | 10% | $0.50 | 快速 linter/type check 分析 |
| Security Analysis | 30% | $1.50 | 深入安全模式检测 |
| Logic Review | 40% | $2.00 | 理解逻辑与架构 |
| Fix Generation | 20% | $1.00 | 生成修复建议 |

**动态提升预算：**
- 若触发预算上限但仍有关键问题未处理，可允许用户批准额外 +$2
- 记录预算超支以便后续成本优化（哪些 PR 最贵？为什么？）

### 实施清单（Implementation Checklist）

**Phase 1：基础设施（Weeks 1-2）**
- [ ] 定义 review 工作流的 typed Action/Observation events
- [ ] 实现 EventStream（例如 PostgreSQL 存储）
- [ ] 实现带 pickle 序列化的 `ReviewState`
- [ ] 搭建基于 Docker 的 sandbox 环境

**Phase 2：工具集成（Weeks 3-4）**
- [ ] 集成 linter（ESLint、Pylint、Mypy 等）
- [ ] 实现 `SecurityAnalyzer` 风险评估
- [ ] 在 sandbox 中加入测试执行
- [ ] 构建 metadata 提取（exit codes、coverage 等）

**Phase 3：Agent 控制（Weeks 5-6）**
- [ ] 实现 `ReviewController` 的 step() 循环
- [ ] 加入循环检测与恢复
- [ ] 实现预算追踪与限制
- [ ] 构建多阶段 review 工作流

**Phase 4：生产加固（Weeks 7-8）**
- [ ] 增加全面的错误处理
- [ ] 实现会话 pause/resume
- [ ] 增加监控与告警
- [ ] 大 PR 压测与负载测试

### 技术栈（Technology Stack）

**参考 OpenHands 的选型：**

```yaml
Core Framework:
    - Language: Python 3.11+ (type hints, async/await)
    - Event Serialization: Pydantic dataclasses
    - State Persistence: pickle + base64 (or protobuf for cross-language)
  
LLM Integration:
    - LLM Router: LiteLLM (multi-provider support)
    - Token Counting: tiktoken
    - Cost Tracking: Custom Metrics class
    - Prompt Management: Jinja2 templates
  
Sandbox Execution:
    - Container Runtime: Docker or Modal
    - Shell Sessions: tmux
    - Code Execution: IPython kernel
  
Storage:
    - Event Stream: PostgreSQL with JSONB columns
    - State Snapshots: S3 or local filesystem
    - Metrics Database: TimescaleDB or InfluxDB
  
Observability:
    - Logging: structlog
    - Tracing: OpenTelemetry
    - Metrics: Prometheus
```

### 测试策略（Testing Strategy）

**单元测试：**

```python
def test_event_causality():
        """Test action→observation links."""
        stream = ReviewEventStream(pr_number=123)
    
        action = AnalyzeFileAction(file_path='src/app.py', analysis_type='security')
        action_id = stream.add_event(action, EventSource.AGENT)
    
        obs = FileAnalysisObservation(
                file_path='src/app.py',
                issues=[{'line': 10, 'severity': 'high', 'message': 'SQL injection'}],
                content='Analysis complete'
        )
        obs._cause = action_id
        stream.add_event(obs, EventSource.ENVIRONMENT)
    
        # Verify causality
        events = stream.search_events()
        assert events[1].cause == events[0].id

def test_budget_limits():
        """Test budget enforcement."""
        budget = ReviewBudget(pr_number=123, max_budget_usd=1.0)
    
        budget.record_llm_call('security_analysis', 10000, 0.50)
        ok, msg = budget.check_budget()
        assert ok
    
        budget.record_llm_call('logic_review', 10000, 0.60)
        ok, msg = budget.check_budget()
        assert not ok  # Budget exceeded
        assert '$1.10' in msg

def test_loop_detection():
        """Test stuck loop detection."""
        detector = ReviewLoopDetector(max_file_reanalysis=3)
    
        # Simulate repeated file analysis
        for _ in range(4):
                detector.record_action(AnalyzeFileAction(
                        file_path='src/app.py', 
                        analysis_type='security'
                ))
    
        stuck, reason = detector.is_stuck()
        assert stuck
        assert 'Re-analyzed src/app.py 4 times' in reason
```

**集成测试：**

```python
async def test_full_review_workflow():
        """Test complete PR review from start to finish."""
        # Setup
        pr_number = 123
        stream = ReviewEventStream(pr_number)
        sandbox = ReviewSandbox(pr_number, commit_sha='abc123')
        await sandbox.setup()
    
        # Phase 1: Run linters
        linter_action = RunLinterAction(linter='eslint', files=['src/**/*.js'])
        stream.add_event(linter_action, EventSource.AGENT)
    
        linter_obs = await sandbox.run_linter('eslint', ['src/**/*.js'])
        linter_obs._cause = linter_action.id
        stream.add_event(linter_obs, EventSource.ENVIRONMENT)
    
        # Phase 2: Security analysis
        security_action = AnalyzeFileAction(file_path='src/auth.js', analysis_type='security')
        stream.add_event(security_action, EventSource.AGENT)
    
        # ... continue workflow
    
        # Verify state
        state = ReviewState.restore(storage, pr_number)
        assert state.current_phase == 'fix_generation'
        assert len(state.issues_found) > 0
    
        # Cleanup
        await sandbox.cleanup()
```

### 成功指标（Success Metrics）

**建议跟踪这些 KPI：**

1. **审查质量（Review Quality）：**
     - Precision：True issues / (True issues + False positives)
     - Recall：Issues found / Total issues in PR
     - 首次反馈耗时：90% PR 在 < 5 分钟内给出第一轮反馈

2. **成本效率（Cost Efficiency）：**
     - 单 PR 平均成本：目标 < $2.00
     - 预算超支率：< 5% PR
     - Token 效率：每发现一个问题的 tokens

3. **可靠性（Reliability）：**
     - 成功率：> 95% PR 能在无错误中完成 review
     - loop 检测：< 1% review 卡在 loop
     - 恢复率：> 90% 短暂错误能自动恢复

4. **审计轨迹（Audit Trail）：**
     - 事件完整性：100% actions 都有 observations
     - 因果一致性：100% observations 都能链接到 actions
     - 回放成功率：100% sessions 可回放

---

**总结：**

OpenHands 证明了：**event sourcing**、**沙箱化执行**、**状态持久化**、**循环检测**与**预算追踪**是生产级 agent 系统的关键组件。采用这些模式可以让 AI code review 服务在可靠性、可审计性与成本效率上更接近“关键开发基础设施”的要求。


