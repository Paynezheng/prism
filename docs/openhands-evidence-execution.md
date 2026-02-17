# OpenHands Evidence Collection & Agent Execution Analysis

*Source: OpenHands @ 5f958ab (2026-02-12)*  
*Repository: third_party/agentic-review-sources/openhands*

## Table of Contents
1. [Overview](#overview)
2. [Agent State Management](#agent-state-management)
3. [Action & Observation Events](#action--observation-events)
4. [Agent Control Loop](#agent-control-loop)
5. [Tool Execution System](#tool-execution-system)
6. [Error Handling & Recovery](#error-handling--recovery)
7. [Comparison with Other Projects](#comparison-with-other-projects)
8. [Recommendations for AI Review Service](#recommendations-for-ai-review-service)

---

## Overview

OpenHands uses a **structured event-driven architecture** to manage agent execution state and collect evidence of actions/observations. Unlike traditional agentic systems that only track LLM messages, OpenHands models every interaction as **typed events** flowing through an **event stream**, creating a comprehensive audit trail of agent behavior.

### Key Concepts

**Event-Driven Execution Model:**
- All agent interactions modeled as **Action** and **Observation** events
- Events flow through a central **EventStream** for persistence and replay
- State reconstruction from event history (event sourcing pattern)
- Support for multi-agent delegation with hierarchical state tracking

**State as Evidence:**
- `State` object captures complete execution context: iterations, metrics, history, delegate levels
- Serialization/deserialization with pickle for session persistence
- Lazy view construction from event history (caching with checksums)
- Separate tracking of global (task-level) and local (subtask-level) metrics

**Action/Observation Pairs:**
- Actions represent agent intent (CmdRunAction, FileEditAction, MessageAction, etc.)
- Observations capture environment responses (CmdOutputObservation, ErrorObservation, etc.)
- Security risk assessment and confirmation mode for dangerous operations
- Type-safe event handling with Pydantic dataclasses

**Control Loop Architecture:**
- AgentController orchestrates agent execution with iteration limits, budget tracking, error recovery
- Agent.step() returns next Action based on current State
- Runtime executes action and returns Observation
- Cycle continues until AgentFinishAction or error/limit reached

### Why This Matters for AI Code Review

OpenHands' evidence collection architecture is **highly relevant for PR review workflows** because:

1. **Complete Audit Trail:** Every tool execution, file read, and reasoning step is captured as typed events — essential for explaining review decisions to developers
2. **Session Persistence:** State serialization enables pausing mid-review and resuming later (crucial for multi-pass review workflows)
3. **Multi-Agent Coordination:** Delegate architecture maps directly to specialized review agents (security, style, logic, tests)
4. **Error Recovery:** Structured error handling with retry logic prevents review failures from transient issues
5. **Metrics Tracking:** Built-in LLM cost/token tracking enables budget management for large PR batches

**Source Code Reference:**
- State management: `openhands/controller/state/state.py`
- Event types: `openhands/events/action/`, `openhands/events/observation/`
- Control loop: `openhands/controller/agent_controller.py`, `openhands/controller/agent.py`

**Architecture Note:**  
The analyzed code is from OpenHands V0 (legacy system, scheduled for removal April 2026). V1 migrated to the [Software Agent SDK](https://github.com/OpenHands/software-agent-sdk), but V0 still demonstrates proven patterns for agentic evidence collection.

---

## Agent State Management

OpenHands uses a comprehensive `State` dataclass to track execution context across agent sessions. Unlike simpler systems that only track conversation history, OpenHands State captures:

### State Structure

**Source:** `openhands/controller/state/state.py:48-121`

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

**Key Features:**

1. **Iteration & Budget Control Flags:**
   - `iteration_flag`: Tracks current iteration count vs. max allowed, with dynamic limit increases
   - `budget_flag`: Optional USD budget limit per task (prevents runaway LLM costs)
   - User can increase limits when agent hits ERROR due to limits

2. **Multi-Agent Delegation:**
   - `delegate_level`: Tracks depth in delegation hierarchy (root=0, each delegate increments by 1)
   - `parent_metrics_snapshot`: Captures parent's LLM metrics before delegation for cost attribution
   - `parent_iteration`: Stores parent's iteration count to calculate local vs global step counts

3. **Event Sourcing Architecture:**
   - `history`: List of all Action/Observation events
   - State can be reconstructed by replaying events from `start_id` to `end_id`
   - Event ranges enable efficient multi-agent isolation (delegates only see their event slice)

### State Persistence

**Serialization:** `openhands/controller/state/state.py:126-173`

OpenHands uses **pickle + base64** for state serialization to enable session pause/resume:

```python
def save_to_session(self, sid: str, file_store: FileStore, user_id: str | None) -> None:
    conversation_stats = self.conversation_stats
    self.conversation_stats = None  # Don't persist ConversationStats, it handles itself
    
    pickled = pickle.dumps(self)
    encoded = base64.b64encode(pickled).decode('utf-8')
    file_store.write(get_conversation_agent_state_filename(sid, user_id), encoded)
    
    self.conversation_stats = conversation_stats  # Restore reference
```

**State Restoration:**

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

**History Reconstruction:** History is NOT pickled (field cleared in `__getstate__`). After restoration, history is rebuilt from event stream using the saved `start_id`/`end_id` range.

### Lazy View Construction

**Source:** `openhands/controller/state/state.py:299-315`

State provides a lazy `view` property that creates condensed event views on-demand with caching:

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

This avoids expensive View construction on every state access while ensuring freshness when events are added.

### State Transitions

**Source:** `openhands/controller/agent_controller.py:700-760`

AgentController manages state transitions with lifecycle hooks:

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

**AgentState Enum Values:**
- `LOADING`: Initial state after creation/restoration
- `RUNNING`: Agent actively executing actions
- `PAUSED`: Temporary pause (user-initiated)
- `AWAITING_USER_INPUT`: Agent waiting for user response
- `AWAITING_USER_CONFIRMATION`: Agent waiting for approval of risky action
- `USER_CONFIRMED`: User approved pending action
- `USER_REJECTED`: User rejected pending action
- `FINISHED`: Task completed successfully (AgentFinishAction)
- `REJECTED`: Agent explicitly rejected task (AgentRejectAction)
- `ERROR`: Unrecoverable error or limit exceeded
- `STOPPED`: User-initiated stop

### Relevance for AI Code Review

State management patterns from OpenHands are directly applicable to PR review workflows:

1. **Session Persistence:** Multi-pass PR review (initial scan → deep analysis → fix suggestions) can pause/resume between LLM calls
2. **Delegation Hierarchies:** Specialized review agents (security, testing, logic) maintain isolated state slices while parent aggregates results
3. **Budget Control:** Critical for production review services to prevent cost overruns on large/complex PRs
4. **Metrics Tracking:** Built-in cost attribution (global vs local) enables per-PR billing and optimization
5. **Event Sourcing:** Complete audit trail of review decisions enables reproducibility and debugging of review logic

---

## Action & Observation Events

OpenHands represents all agent interactions as **typed events** that flow through a central event stream. This creates a structured evidence trail of what actions the agent attempted and what responses the environment produced.

### Event Hierarchy

**Base Classes:** `openhands/events/action/action.py`, `openhands/events/observation/observation.py`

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

### Core Action Types

**1. Command Execution:** `openhands/events/action/commands.py`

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

**2. File Operations:** `openhands/events/action/files.py`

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

**3. Agent Control Actions:**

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

### Core Observation Types

**1. Command Output:** `openhands/events/observation/commands.py:92-232`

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

**Key Feature:** Metadata extraction from PS1 prompt injection. OpenHands modifies the shell prompt to emit JSON metadata after each command:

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

This enables reliable exit code tracking and environment state monitoring without shell wrapping complexity.

**Output Truncation:** Content is automatically truncated to `MAX_CMD_OUTPUT_SIZE` (30,000 chars) to prevent oversized observations from clogging the event stream and LLM context.

**2. File Operation Observations:** `openhands/events/observation/files.py`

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

**Diff Visualization:** FileEditObservation lazily computes and caches diff visualization for LLM consumption, showing before/after hunks with line numbers and change markers (`-`/`+`).

**3. Error & Delegate Observations:**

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

### Confirmation & Security

Actions can require user confirmation before execution (e.g., destructive file operations, risky shell commands):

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

**Security Analysis Flow:** `openhands/controller/agent_controller.py:224-258`

```python
async def _handle_security_analyzer(self, action: Action) -> None:
    if self.security_analyzer:
        action.security_risk = await self.security_analyzer.security_risk(action)
    else:
        # Fail-safe: treat all actions as UNKNOWN risk when no analyzer configured
        action.security_risk = ActionSecurityRisk.UNKNOWN
```

When `confirmation_mode=True`, actions with `HIGH` or `UNKNOWN` risk trigger state transition to `AWAITING_USER_CONFIRMATION`, pausing execution until user approves/rejects.

### Event Stream Architecture

All events flow through a central **EventStream** that provides:

1. **Event Persistence:** Events are appended to stream storage (e.g., local files, S3)
2. **Event IDs:** Each event gets monotonic ID for ordering and causality tracking
3. **Causality Links:** Observations reference the Action ID that triggered them (`observation.cause = action.id`)
4. **Search & Filtering:** `search_events(start_id, end_id, event_types)` enables efficient retrieval
5. **Subscriptions:** Event stream subscribers (e.g., AgentController) receive notifications on new events

**Event Sourcing Pattern:** State reconstruction works by replaying events from stream rather than loading snapshots. This enables:
- **Time-travel debugging:** Replay events up to specific ID to reproduce state
- **Audit trails:** Complete history of agent actions and environment responses
- **Multi-agent isolation:** Each delegate sees only events in its `start_id`/`end_id` range

### Relevance for AI Code Review

OpenHands' Action/Observation architecture provides valuable patterns for PR review tools:

1. **Structured Evidence Collection:** Every file read, AST parse, linter run becomes a typed Observation — far more queryable than free-form LLM messages
2. **Diff Visualization:** FileEditObservation's diff rendering logic is directly applicable to showing proposed code changes
3. **Security Gates:** Confirmation mode prevents agents from auto-merging/pushing without human approval
4. **Causality Tracking:** Linking review comments (observations) to specific code analysis actions enables traceability
5. **Tool Call Metadata:** PS1 injection pattern shows how to extract structured metadata from external tools (exit codes, working dirs, etc.)
6. **Content Truncation:** Automatic truncation of large outputs prevents context window bloat when analyzing big PRs

---

## Agent Control Loop

OpenHands orchestrates agent execution through an event-driven control loop coordinated by `AgentController`. The loop follows a reactive pattern: **Event → Should Step? → Agent.step() → Action → Runtime Execution → Observation → Repeat**.

### Control Loop Architecture

**Source:** `openhands/controller/agent_controller.py:408-504`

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

### Should Step Logic

**Source:** `openhands/controller/agent_controller.py:414-438`

The controller determines whether to take a step based on incoming events:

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

**Key Insight:** Agent steps are **reactive**. The agent only runs `step()` when:
1. User sends a message
2. An observation arrives (command output, file read result, error, etc.)
3. Special control actions occur (delegation, condensation)

This ensures the agent doesn't spin in a tight loop but waits for environmental feedback.

### Core Step Execution

**Source:** `openhands/controller/agent_controller.py:870-1020`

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

**Pending Action Mechanism:** When an action is `runnable` (requires runtime execution), it's marked as `_pending_action`. The controller won't take another step until an Observation with matching `cause` ID arrives, clearing the pending action.

This prevents the agent from generating multiple actions while waiting for runtime responses.

---

## Tool Execution System

OpenHands separates **action generation** (LLM-driven) from **action execution** (runtime environment). This decoupling enables sandboxed execution, retry logic, and observation capture.

### Runtime Architecture

**Directory:** `openhands/runtime/`

OpenHands supports multiple runtime implementations:
- **Docker Runtime:** Executes actions in isolated Docker containers
- **Modal Runtime:** Executes actions in Modal serverless functions
- **E2B Runtime:** Uses E2B sandboxes for code execution
- **Local Runtime:** Direct execution on host machine (development only)

All runtimes implement a common interface for executing runnable actions and returning observations.

### Action Execution Flow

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

### Shell Command Execution

**CmdRunAction Execution:**

1. **Tmux Session Management:** OpenHands maintains a persistent tmux session for each agent to preserve shell state (environment variables, working directory, background processes)

2. **PS1 Metadata Injection:** Before executing commands, the runtime injects a custom PS1 prompt (see `CmdOutputMetadata.to_ps1_prompt()`) that emits JSON metadata after each command:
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

3. **Command Execution:** Runtime sends command to tmux session and captures output

4. **Metadata Parsing:** Runtime extracts JSON metadata using regex (`CMD_OUTPUT_METADATA_PS1_REGEX`), removes it from visible output, and populates `CmdOutputObservation.metadata`

5. **Output Truncation:** If output exceeds 30K characters, it's truncated to prevent context window bloat

**Blocking vs Non-Blocking Commands:**
- **Non-blocking (default):** Command runs in tmux, agent proceeds after receiving output
- **Blocking:** Command runs with timeout, agent waits for completion (used for long-running operations like `make build`)

### File Operations Execution

**FileEditAction supports two modes:**

1. **LLM-Based Editing (`impl_source=FileEditSource.LLM_BASED_EDIT`):**
   - Agent specifies `path`, `content`, `start`, `end` (line range)
   - Runtime reads file, replaces lines [start:end] with content
   - Returns `FileEditObservation` with diff visualization

2. **OH_ACI Tool-Based Editing (`impl_source=FileEditSource.OH_ACI`):**
   - Agent uses structured commands: `create`, `str_replace`, `insert`, `undo_edit`
   - `str_replace`: Find exact `old_str`, replace with `new_str` (inspired by Aider)
   - `insert`: Insert `new_str` after `insert_line`
   - `undo_edit`: Revert last edit
   - More reliable than LLM-based for precise edits (avoids line number confusion)

**FileReadAction Execution:**
- Runtime reads file from sandbox filesystem
- Supports partial reads (start/end line range)
- Returns `FileReadObservation` with content
- Content may be truncated for large files

### IPython Execution

**IPythonRunCellAction Execution:**

1. **Kernel Management:** Runtime maintains persistent IPython kernel for each agent session
2. **Code Execution:** Submits code to kernel, captures output/errors/display data
3. **State Preservation:** Variables, imports, and definitions persist across cells (like Jupyter)
4. **Restart Recovery:** If kernel crashes, runtime restarts it and re-runs `kernel_init_code`
5. **Output Capture:** Returns stdout, stderr, execution results, and rich display outputs (plots, HTML, etc.)

### Relevance for AI Code Review

OpenHands' runtime architecture demonstrates critical patterns for PR review tools:

1. **Sandboxed Execution:** Running linters, tests, and code analysis in isolated environments prevents malicious code from escaping
2. **Persistent State:** Shell session and IPython kernel preservation enables multi-step analysis (install deps → run tests → analyze coverage)
3. **Metadata Extraction:** PS1 injection pattern shows how to reliably extract structured metadata (exit codes, environment state) from external tools
4. **Timeout Enforcement:** Prevents review jobs from hanging on infinite loops or slow operations
5. **Output Management:** Automatic truncation prevents large test outputs or compilation logs from overwhelming context

---

## Error Handling & Recovery

OpenHands implements multi-layered error handling to gracefully recover from LLM failures, runtime errors, and agent loops. The system distinguishes between **recoverable errors** (emit ErrorObservation, let agent retry) and **terminal errors** (set state to ERROR, require user intervention).

### Error Classification

**Source:** `openhands/controller/agent_controller.py:376-413`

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

**Error Categories:**

1. **LLM API Errors:** Rate limits, authentication failures, context window exceeded → Set state to ERROR, user must intervene
2. **LLM Parsing Errors:** Malformed action, no action returned, function call validation failed → Emit ErrorObservation, agent retries
3. **Runtime Errors:** Command execution failures, file not found, permission denied → Emit ErrorObservation, agent adapts
4. **Loop Detection:** Agent stuck repeating same actions → Offer recovery options
5. **Control Limit Errors:** Max iterations or budget exceeded → Set state to ERROR, allow user to increase limits

### Recoverable Error Handling

**LLM Parsing Errors:** `openhands/controller/agent_controller.py:930-950`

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

**Key Pattern:** Recoverable errors become `ErrorObservation` events that the agent sees on the next step. The LLM can read the error message and adjust its approach (e.g., fix function call parameters, change strategy).

**Context Window Exceeded:** `openhands/controller/agent_controller.py:951-976`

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
            raise LLMContextWindowExceedError()
```

This triggers the memory condenser pipeline to summarize/compress history before retrying the LLM call.

### Loop Detection & Recovery

**Source:** `openhands/controller/stuck.py` (StuckDetector), `openhands/controller/agent_controller.py:1150-1210`

OpenHands detects when agents repeat the same action patterns (e.g., running same command 3 times, editing same file repeatedly with no progress).

**Loop Recovery Flow:**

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

**Recovery Option 1: Truncate to Loop Start**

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

This rewinds the agent to just before the loop started, preserving earlier context.

**Recovery Option 2: Replay Last User Message**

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

This effectively gives the agent a "fresh start" on the same task.

### Control Limit Recovery

**Source:** `openhands/controller/agent_controller.py:700-760`

When agent hits iteration or budget limits:

```python
async def set_agent_state_to(self, new_state: AgentState) -> None:
    old_state = self.state.agent_state
    self.state.agent_state = new_state
    
    # Allow user to increase limits when recovering from ERROR
    if old_state == AgentState.ERROR and new_state == AgentState.RUNNING:
        self.state_tracker.maybe_increase_control_flags_limits(self.headless_mode)
```

**Limit Increase Flow:**

1. Agent hits max iterations (e.g., 100 steps) → State = ERROR
2. User clicks "Continue" or sends new message
3. Controller detects ERROR → RUNNING transition
4. `maybe_increase_control_flags_limits()` increases max_value by `limit_increase_amount` (default: 100)
5. Agent resumes with extended budget

This allows agents to self-recover on complex tasks without full restarts.

### Pending Action Cleanup

**Source:** `openhands/controller/agent_controller.py:640-682`

When agent stops (ERROR or STOPPED state), pending runnable actions must be properly closed:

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

This ensures every action has a corresponding observation (even if it's an error), maintaining event pair consistency for tools like function calling.

### Relevance for AI Code Review

OpenHands' error handling demonstrates essential patterns for robust PR review systems:

1. **Graceful Degradation:** Parse errors don't crash review - they become feedback for the agent to retry with corrected approach
2. **Loop Prevention:** Critical for review agents that might get stuck re-running failing tests or linters
3. **Context Window Management:** Automatic condensation when history grows too large (essential for large PRs with many files)
4. **Budget Control:** Prevents runaway costs from infinite retry loops
5. **Audit Trail Integrity:** Even failed actions get ErrorObservation entries - complete evidence of what was attempted
6. **Recovery Mechanisms:** Truncation and replay enable continuing reviews that hit temporary issues without full restarts

---

## Comparison with Other Projects

OpenHands' evidence collection and execution architecture offers unique capabilities compared to the previously analyzed projects.

### Feature Comparison Matrix

| Feature | OpenHands | PR-Agent | Aider | Continue | Sweep |
|---------|-----------|----------|-------|----------|-------|
| **Event-Driven Architecture** | ✅ Full event stream | ❌ Direct LLM messages | ❌ Direct tool calls | ⚠️ Partial (steps tracking) | ⚠️ Partial (GitHub events) |
| **Typed Action/Observation** | ✅ Pydantic dataclasses | ❌ Unstructured | ❌ Dict-based | ❌ Unstructured | ⚠️ GitHub API types |
| **Event Persistence** | ✅ Durable event stream | ❌ In-memory only | ❌ In-memory only | ❌ In-memory only | ✅ GitHub as storage |
| **State Serialization** | ✅ Pickle + session files | ❌ Not supported | ❌ Not supported | ❌ Not supported | ⚠️ Partial (GitHub state) |
| **Multi-Agent Delegation** | ✅ Hierarchical delegates | ❌ No | ❌ No | ❌ No | ⚠️ Parallel agents (no hierarchy) |
| **Loop Detection** | ✅ StuckDetector w/ recovery | ❌ No | ❌ No | ❌ No | ❌ No |
| **Security Confirmation** | ✅ Risk-based confirmation | ❌ No | ⚠️ CLI prompts only | ❌ No | ❌ No |
| **Iteration Limits** | ✅ Dynamic w/ user increase | ✅ Config-based | ❌ No | ❌ No | ✅ Config-based |
| **Budget Tracking** | ✅ Real-time LLM cost | ❌ No | ❌ No | ❌ No | ❌ No |
| **Sandboxed Execution** | ✅ Docker/Modal/E2B | ❌ Direct execution | ❌ Direct execution | ❌ Direct execution | ✅ Modal/E2B |
| **Persistent Shell State** | ✅ Tmux sessions | ❌ No | ❌ No | ❌ No | ⚠️ Container state |
| **Metadata Extraction** | ✅ PS1 injection | ❌ No | ❌ No | ❌ No | ❌ No |
| **Context Window Recovery** | ✅ Auto-condensation | ❌ Manual retry | ⚠️ Partial truncation | ❌ Fails | ❌ Fails |
| **Replay/Debug Mode** | ✅ Trajectory replay | ❌ No | ❌ No | ❌ No | ❌ No |

### Unique Differentiators

**1. Complete Audit Trail**

OpenHands is the **only project** that captures every interaction as typed, persistent events. This enables:
- **Time-travel debugging:** Replay events up to any point to reproduce state
- **Causal analysis:** Every observation links to the action that caused it
- **Evidence graphs:** Visualize agent decision trees and tool usage patterns

PR-Agent, Aider, Continue, and Sweep all use in-memory tracking that's lost after session ends.

**2. Session Persistence & Resumption**

OpenHands supports **pause/resume** across days/weeks:
- Serialize full state (including metrics, iteration counts, delegate levels)
- Restore from saved session and continue from exact same point
- Critical for long-running code analysis tasks

No other project supports this - all require completing tasks in single sessions.

**3. Hierarchical Multi-Agent Delegation**

OpenHands enables **recursive delegation** with isolated state slices:
- Parent agent delegates subtask to specialist (e.g., SecurityAgent, TestAgent)
- Delegate operates on event range `[parent.end_id+1, delegate.end_id]`
- Parent aggregates results and continues

Sweep has parallel agents but no hierarchy. Others are single-agent only.

**4. Loop Detection with Recovery**

OpenHands **automatically detects** when agents repeat actions and offers recovery:
- Truncate to before loop started
- Replay last user message with fresh context
- Stop agent entirely

This prevents infinite loops from burning through budget. Other projects rely on iteration limits without loop awareness.

**5. Security Confirmation Gates**

OpenHands **risk-assesses** every action before execution:
- `SecurityAnalyzer` evaluates commands/file edits
- `HIGH` risk actions require user confirmation
- Prevents auto-merging dangerous changes

Only Aider has basic confirmation prompts. Others execute actions without safety checks.

**6. Sandboxed Execution with State Preservation**

OpenHands combines **isolation** (Docker/Modal/E2B) with **state persistence** (tmux sessions, IPython kernels):
- Install dependencies in iteration 1, they persist in iteration 50
- Background processes (dev servers, databases) stay alive across actions
- Environment variables and working directory preserved

Sweep has sandboxes but no state preservation. Others execute directly on host.

**7. PS1 Metadata Injection**

OpenHands **reliably extracts** exit codes, working directories, and interpreter paths from shell commands using PS1 prompt injection. This avoids:
- Shell wrapper complexity (Aider's approach)
- Manual parsing of `echo $?` (fragile)
- Missing exit codes entirely (Continue, PR-Agent)

**8. Context Window Recovery**

When LLM runs out of context, OpenHands **automatically condenses** history using LLM summarization, then retries. Other projects:
- **PR-Agent:** Fails with error, user must manually retry with smaller scope
- **Aider:** Truncates to recent messages (loses early context)
- **Continue, Sweep:** Crash with context window error

### Architecture Lessons from OpenHands

**For Building AI Code Review Tools:**

1. **Event Sourcing > Message History:** Typed events enable structured queries ("show all file edits in last 10 steps"), not possible with flat message lists
2. **Causality Links Critical:** Linking observations to actions enables root cause analysis of review decisions
3. **Persistent Sessions Essential:** Multi-pass review (initial → deep → fixes) requires pause/resume
4. **Security Gates Mandatory:** Auto-executing code changes without confirmation is dangerous
5. **Loop Detection Prevents Waste:** Review agents can get stuck re-running failing linters
6. **Sandboxing Non-Negotiable:** Running untrusted PR code on review server creates security risks

---

## Recommendations for AI Review Service

Based on OpenHands' proven architecture for evidence collection and agent execution, here are concrete recommendations for building a production-grade AI code review service.

### Recommendation 1: Adopt Event Sourcing for Review Audit Trails

**Pattern from OpenHands:** All actions and observations are typed events flowing through a persistent event stream.

**Apply to PR Review:**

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

**Benefits:**
- Complete audit trail: "Why did the agent flag this security issue?" → Trace back through events
- Reproducibility: Replay events to debug review decisions
- Analytics: Query event stream for metrics (avg review time, most common issues, etc.)

**Implementation:**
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

### Recommendation 2: Implement Sandboxed Tool Execution

**Pattern from OpenHands:** Runtime executes actions in isolated Docker/Modal/E2B containers with tmux state preservation.

**Apply to PR Review:**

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

**Security Benefits:**
- Malicious PR code can't escape sandbox
- Resource limits prevent DoS attacks
- No contamination between PR reviews

### Recommendation 3: State Persistence for Multi-Pass Review

**Pattern from OpenHands:** State serialization with pickle enables session pause/resume.

**Apply to PR Review:**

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

**Multi-Pass Review Workflow:**

1. **Phase 1: Initial Scan (Fast Pass)**
   - Run linters, type checkers, security scanners
   - Collect quick wins: style violations, obvious bugs
   - Save state after phase 1

2. **Phase 2: Deep Analysis (Slow Pass)**
   - LLM reviews logic, architecture, test coverage
   - Analyzes complex code patterns
   - Save state after phase 2

3. **Phase 3: Fix Generation**
   - LLM proposes fixes for identified issues
   - Generate suggested commits
   - Save state with final results

Each phase can pause/resume independently, enabling:
- Interrupt review if new commits pushed
- Resume from failure without re-running expensive analysis
- Batch multiple PRs efficiently

### Recommendation 4: Loop Detection to Prevent Infinite Analysis

**Pattern from OpenHands:** StuckDetector identifies repeated action patterns and offers recovery.

**Apply to PR Review:**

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

**Recovery Strategy:**
- Stop current analysis phase
- Move to next phase or request human review
- Log loop event for debugging agent reasoning

### Recommendation 5: Budget Tracking for Cost Control

**Pattern from OpenHands:** Real-time LLM cost tracking with budget limits and dynamic increases.

**Apply to PR Review:**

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

**Budget Allocation Strategy:**

| Review Phase | Budget % | Typical Cost | Purpose |
|--------------|----------|--------------|---------|
| Initial Scan | 10% | $0.50 | Quick linter/type check analysis |
| Security Analysis | 30% | $1.50 | Deep security pattern detection |
| Logic Review | 40% | $2.00 | Understand code logic, architecture |
| Fix Generation | 20% | $1.00 | Generate suggested fixes |

**Dynamic Budget Increase:**
- If review hits budget limit but has critical issues unfixed, allow user to approve +$2 increase
- Track budget overruns for cost optimization (which PRs are expensive?)

### Implementation Checklist

**Phase 1: Foundation (Weeks 1-2)**
- [ ] Define typed Action/Observation events for review workflow
- [ ] Implement EventStream with PostgreSQL storage
- [ ] Create ReviewState with pickle serialization
- [ ] Set up Docker-based sandbox environment

**Phase 2: Tool Integration (Weeks 3-4)**
- [ ] Integrate linters (ESLint, Pylint, Mypy, etc.)
- [ ] Implement SecurityAnalyzer for risk assessment
- [ ] Add test execution in sandbox
- [ ] Build metadata extraction (exit codes, coverage, etc.)

**Phase 3: Agent Control (Weeks 5-6)**
- [ ] Implement ReviewController with step() loop
- [ ] Add loop detection and recovery
- [ ] Implement budget tracking and limits
- [ ] Build multi-phase review workflow

**Phase 4: Production Hardening (Weeks 7-8)**
- [ ] Add comprehensive error handling
- [ ] Implement session pause/resume
- [ ] Build monitoring and alerts
- [ ] Load testing with large PRs

### Technology Stack

**Based on OpenHands' Choices:**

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

### Testing Strategy

**Unit Tests:**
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

**Integration Tests:**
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

### Success Metrics

**Track These KPIs:**

1. **Review Quality:**
   - Precision: True issues / (True issues + False positives)
   - Recall: Issues found / Total issues in PR
   - Time to first feedback: < 5 minutes for 90% of PRs

2. **Cost Efficiency:**
   - Average cost per PR: Target < $2.00
   - Budget overrun rate: < 5% of PRs
   - Token efficiency: Tokens per issue found

3. **Reliability:**
   - Success rate: > 95% of PRs reviewed without errors
   - Loop detection: < 1% of reviews stuck in loops
   - Recovery rate: > 90% of transient errors recovered automatically

4. **Audit Trail:**
   - Event completeness: 100% of actions have observations
   - Causality integrity: 100% of observations link to actions
   - Replay success: 100% of sessions can be replayed

---

**Summary:**

OpenHands demonstrates that **event sourcing**, **sandboxed execution**, **state persistence**, **loop detection**, and **budget tracking** are critical components for production-grade agentic systems. By adopting these patterns, AI code review services can achieve the reliability, auditability, and cost-efficiency required for mission-critical developer workflows.
