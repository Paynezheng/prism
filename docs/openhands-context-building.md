# OpenHands Context Building Implementation

**Purpose:** Analyze OpenHands' memory and context management system for long-running agent sessions.

**Source Project:** OpenHands (formerly OpenDevin)  
**Commit:** 5f958ab (2026-02-12)

**Cross-reference:** See [reading-plan-openhands.md](./reading-plan-openhands.md) for code reading plan.

---

## Table of Contents

1. [Overview](#overview)
2. [Memory System Architecture](#memory-system-architecture)
3. [Conversation Memory](#conversation-memory)
4. [Memory Condenser Pipeline](#memory-condenser-pipeline)
5. [Condensation Strategies](#condensation-strategies)
6. [Token Budget Management](#token-budget-management)
7. [Comparison with Other Projects](#comparison-with-other-projects)
8. [Recommendations](#recommendations)

---

## Overview

**OpenHands' memory system** addresses the core challenge of managing long-running agent sessions: **how to fit unbounded execution history into bounded LLM context windows**.

Unlike code review agents (single PR analysis), OpenHands agents can run for hours or days, accumulating thousands of actions and observations. The system must:

1. **Preserve critical information** - Don't lose task requirements, code state, or user instructions
2. **Compress old events** - Summarize distant history to free context space
3. **Maintain coherence** - Ensure the LLM can still understand the conversation flow
4. **Handle token budgets** - Respect both hard limits (model context window) and soft limits (user preferences)

**Key innovation:** **Multi-stage condenser pipeline** that progressively compresses events using different strategies.

**Architecture layers:**

| Layer | Purpose | Key Components |
|-------|---------|----------------|
| **View** | Event filtering | `View.from_events()` - respects condensation markers |
| **ConversationMemory** | Message formatting | Converts events → LLM messages (tool calls, images, text) |
| **Condenser** | History compression | `LLMSummarizingCondenser`, `ConversationWindowCondenser` |
| **Memory** | Information retrieval | Microagent knowledge, workspace context |

**Flow:**
```
Raw Events → View (filter condensed) → Condenser (compress if needed) 
  → ConversationMemory (format) → LLM Messages
```

Source: `openhands/memory/` directory

## Memory System Architecture

### Core Components

**1. View** - Filtered event sequence

Source: `openhands/memory/view.py`

```python
class View(BaseModel):
    """Linearly ordered view of events ready for LLM input."""
    
    events: list[Event]
    unhandled_condensation_request: bool = False
    forgotten_event_ids: set[int] = set()  # Compressed event IDs
```

**Key method:** `View.from_events(events)` - Static factory that:
- Scans for `CondensationAction` events
- Marks forgotten events (`forgotten_event_ids`)
- Inserts summary at `summary_offset`
- Detects unhandled condense requests

**Example condensing flow:**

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

**2. Memory** - Information retrieval orchestrator

Source: `openhands/memory/memory.py:42-405`

```python
class Memory:
    """Listens to EventStream for RecallAction, publishes RecallObservation."""
    
    event_stream: EventStream
    repo_microagents: dict[str, RepoMicroagent]
    knowledge_microagents: dict[str, KnowledgeMicroagent]
    
    repository_info: RepositoryInfo | None
    runtime_info: RuntimeInfo | None
```

**Responsibilities:**
- Load global microagents from `openhands/skills/`
- Load user microagents from `~/.openhands/microagents/`
- Handle `RecallAction` (workspace context, knowledge retrieval)
- Inject repo structure, runtime info into context

**Recall types:**
- `WORKSPACE_CONTEXT` - Repository structure, runtime environment, microagent knowledge
- `KNOWLEDGE` - Triggered microagent outputs (e.g., "how to use pytest")

**3. ConversationMemory** - Event → Message converter

Source: `openhands/memory/conversation_memory.py:57-899`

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

**Key transformations:**
- `Action` → `Message(role="assistant")` with tool calls
- `Observation` → `Message(role="tool")` with results
- `MessageAction` → `Message(role="user")`
- Handles vision (image URLs in `ImageContent`)
- Truncates large observations (`max_message_chars`)

**Tool call handling (function calling mode):**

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

**4. Condenser** - History compression

Source: `openhands/memory/condenser/condenser.py`

```python
class Condenser(ABC):
    """Reduce events into a smaller list."""
    
    @abstractmethod
    def condense(self, View) -> View | Condensation:
        """Return compressed view or condensation action."""
```

**Two outcomes:**
- Return `View` - No compression needed, pass through
- Return `Condensation` - Trigger compression, agent returns `CondensationAction`

**RollingCondenser pattern:**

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

### Condensation Lifecycle

**Step 1: Agent detects context limit approaching**

```python
# In agent loop (simplified)
state = current_state()
view_or_condensation = condenser.condensed_history(state)

if isinstance(view_or_condensation, Condensation):
    # Return condensation action instead of regular action
    return view_or_condensation.action
```

**Step 2: CondensationAction added to event stream**

```python
condensation_action = CondensationAction(
    forgotten_events_start_id=10,
    forgotten_events_end_id=50,
    forgotten=[10, 11, 12, ..., 50],  # Event IDs to forget
    summary="Agent read files, made edits, ran tests...",
    summary_offset=2,  # Insert summary after event 2
)
```

**Step 3: Next iteration, View filters events**

```python
# View.from_events() detects CondensationAction
view = View.from_events(all_events)
# - Removes events with IDs in forgotten set
# - Inserts AgentCondensationObservation at summary_offset
# - Returns compressed view
```

**Step 4: Agent continues with compressed context**

Now the LLM sees:
```
SystemMessage(...)
UserMessage("Fix bug")
AgentCondensationObservation("Summary of first 40 events: ...")
... recent 50 events ...
```

---

## Conversation Memory

**Purpose:** Transform OpenHands events into the message format required by LLMs (OpenAI API-compatible).

Source: `openhands/memory/conversation_memory.py`

### Event Processing Pipeline

**Entry point:**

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

**Steps:**

**1. Ensure proper conversation start**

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

**2. Convert events to messages**

```python
for event in events:
    if isinstance(event, Action):
        messages_to_add = self._process_action(action=event, ...)
    elif isinstance(event, Observation):
        messages_to_add = self._process_observation(obs=event, ...)
```

**Action → Message mapping:**

| Action Type | Message Role | Special Handling |
|-------------|--------------|------------------|
| `MessageAction(source='user')` | `user` | Direct text or image content |
| `MessageAction(source='agent')` | `assistant` | Agent thinking/messaging |
| `CmdRunAction`, `FileReadAction`, etc. | `assistant` | Tool calls if function calling enabled |
| `AgentThinkAction` | Usually skipped | Internal reasoning |

**Observation → Message mapping:**

| Observation Type | Message Role | Special Handling |
|-----------------|--------------|------------------|
| `CmdOutputObservation` | `tool` | Truncate if `max_message_chars` set |
| `FileReadObservation` | `tool` | Truncate large files |
| `IPythonRunCellObservation` | `tool` | Code execution results |
| `BrowserOutputObservation` | `tool` | Screenshots as ImageContent if SOMvisual browsing enabled |
| `AgentCondensationObservation` | `assistant` | Summary injection |

**3. Handle function calling (tool use)**

**Problem:** LLMs expect tool calls in a specific order:
1. Assistant message with `tool_calls` array
2. Tool messages with `tool_call_id` referencing the call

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

**4. Vision support (image content)**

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

**5. Apply final formatting**

```python
def _apply_user_message_formatting(self, messages):
    """Add double newline between consecutive user messages."""
    for i, msg in enumerate(messages):
        if msg.role == 'user' and prev_role == 'user':
            # Add separation
            msg.content[0].text = '\n\n' + msg.content[0].text
```

**6. Filter unmatched tool calls**

```python
@staticmethod
def _filter_unmatched_tool_calls(messages):
    """Remove messages with tool calls that have no corresponding results."""
    # Prevents LLM errors from incomplete tool call sequences
```

### Message Content Types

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

## Memory Condenser Pipeline

**OpenHands uses a pipeline architecture** that chains multiple condensers together, each optimizing for different aspects.

Source: `openhands/memory/condenser/impl/pipeline.py`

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

**Typical pipeline (configured):**

```python
pipeline = CondenserPipeline([
    ObservationMaskingCondenser(),       # 1. Mask sensitive observations
    BrowserOutputCondenser(),            # 2. Compress browser screenshots
    ConversationWindowCondenser(),       # 3. Truncate old events (rolling window)
    LLMSummarizingCondenser(llm, ...),   # 4. LLM-based summarization
])
```

**Processing flow:**

1. **ObservationMaskingCondenser** - Remove observations with no corresponding action (dangling)
2. **BrowserOutputCondenser** - Compress browser observations (remove large screenshots, keep text)
3. **ConversationWindowCondenser** - Apply rolling window (keep essential + recent ~50%)
4. **LLMSummarizingCondenser** - If still too large, ask LLM to summarize

Each condenser can:
- Pass through (`return view`)
- Transform (`return modified_view`)
- Trigger condensation (`return Condensation(action=...)`)

---

## Condensation Strategies

### Strategy 1: LLM Summarizing (Primary)

**Source:** `openhands/memory/condenser/impl/llm_summarizing_condenser.py:17-183`

**Purpose:** Use LLM to generate human-readable summaries of forgotten events.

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

**Trigger condition:**

```python
def should_condense(self, view: View) -> bool:
    return len(view) > self.max_size or view.unhandled_condensation_request
```

**Condensation algorithm:**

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

**Example summary output:**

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

**Key innovation:** Task-aware summarization that preserves context critical for long-running tasks.

---

### Strategy 2: Conversation Window (Rolling Truncation)

**Source:** `openhands/memory/condenser/impl/conversation_window_condenser.py:16-189`

**Purpose:** Simple rolling window - keep essential events + recent half.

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

**Advantages:**
- Fast (no LLM call)
- Deterministic
- Preserves conversation structure

**Disadvantages:**
- No semantic understanding
- Loses information permanently

---

### Strategy 3: Structured Summary

**Source:** `openhands/memory/condenser/impl/structured_summary_condenser.py`

**Purpose:** Multi-pass summarization with structured extraction.

**Process:**

1. **Extract task structure** using LLM
2. **Identify key events** (file changes, test results, errors)
3. **Generate structured summary** with sections:
   - Task objectives
   - Completed actions
   - Pending work
   - Code state
   - Error history

**More sophisticated than LLMSummarizingCondenser but slower.**

---

### Strategy 4: LLM Attention

**Source:** `openhands/memory/condenser/impl/llm_attention_condenser.py`

**Purpose:** Ask LLM which events are important, forget the rest.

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

**Advantage:** Semantic importance filtering  
**Disadvantage:** Expensive (LLM scores every event)

---

### Strategy 5: Browser Output Compression

**Source:** `openhands/memory/condenser/impl/browser_output_condenser.py`

**Purpose:** Specialized condenser for browser observations with screenshots.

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

**Use case:** Vision-enabled browsing generates large screenshots - compress before hitting token limit.

---

### Strategy 6: Amortized Forgetting

**Source:** `openhands/memory/condenser/impl/amortized_forgetting_condenser.py`

**Purpose:** Gradually forget events over time (exponential decay).

**Algorithm:**
- Track "importance score" for each event
- Decay score over time
- Forget events below threshold
- Recent events have higher importance

**Use case:** Long-running sessions where gradual forgetting is preferred over abrupt truncation.

---

## Token Budget Management

**OpenHands manages token usage at multiple levels:**

### Level 1: Agent-Level Config

```python
class AgentConfig:
    llm_config: LLMConfig
    memory_max_threads: int = 4  # Max conversation threads to track
```

### Level 2: Condenser Config

```python
class LLMSummarizingCondenserConfig:
    max_size: int = 100          # Trigger condensation at N events
    keep_first: int = 1          # Always keep first N events
    max_event_length: int = 10_000  # Truncate event strings
```

### Level 3: ConversationMemory Truncation

```python
def process_events(
    self,
    condensed_history: list[Event],
    max_message_chars: int | None = None,  # Per-message char limit
    ...
):
```

**Truncation at observation processing:**

```python
# openhands/memory/conversation_memory.py
def _process_observation(self, obs, max_message_chars, ...):
    content = obs.content
    
    if max_message_chars:
        content = truncate_content(content, max_chars=max_message_chars)
    
    return Message(role="tool", content=content)
```

**Truncation utility:**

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

### Level 4: LLM Token Counting

**OpenHands uses LiteLLM's token counting:**

```python
from litellm import token_counter

def count_tokens(messages: list[Message], model: str) -> int:
    return token_counter(model=model, messages=messages)
```

**Metadata tracking:**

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

### Token Budget Workflow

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

**Adaptive condensation:**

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

## Comparison with Other Projects

| Feature | OpenHands | PR-Agent | Aider | Continue | Sweep |
|---------|-----------|----------|-------|----------|-------|
| **Primary Strategy** | LLM summarization | Dynamic context extension | Repo map (tree-sitter) | Provider-based | Patch grouping |
| **Token Limit Handling** | Multi-stage pipeline | Fit-to-budget selection | PageRank ranking | User-configurable | Clustering |
| **Compression Trigger** | Event count > threshold | Token count > limit | Lazy loading | No auto-compression | Per review group |
| **Summary Storage** | In event stream | N/A (ephemeral) | Repo map cache | N/A | Review metadata |
| **Task Awareness** | ✅ Structured summary | ❌ Stateless | ⚠️ Implicit (file focus) | ❌ Stateless | ✅ Task tracking |
| **Long Sessions** | ✅ Designed for it | ❌ Single-shot | ⚠️ Session-based | ⚠️ Session-based | ❌ Single PR |
| **Vision Support** | ✅ Screenshot compression | ❌ | ❌ | ⚠️ Optional | ❌ |

**Key differentiators:**

### OpenHands vs. Aider

**Aider:**
- Uses **repo map** (symbol tree) - constant size regardless of history
- Ranks symbols by PageRank (references)
- No event compression - just selective file inclusion

**OpenHands:**
- Uses **event summary** - compresses execution history
- Maintains conversation coherence across days
- Explicitly tracks task state

**When to use Aider's approach:** Code navigation with large repos  
**When to use OpenHands' approach:** Long-running tasks with state

---

### OpenHands vs. PR-Agent

**PR-Agent:**
- **Dynamic context extension** - expands diff hunks with surrounding lines
- **Fit-to-budget** - prioritizes content by importance, fits to token limit
- Stateless - each review is independent

**OpenHands:**
- **Event summarization** - reduces history length
- **Stateful** - maintains context across sessions
- Task-aware summaries preserve goals

**When to use PR-Agent's approach:** Single-shot analysis (PR review, issue analysis)  
**When to use OpenHands' approach:** Interactive debugging, multi-step development

---

### OpenHands vs. Sweep

**Sweep:**
- **Patch grouping** - clusters file changes by semantic similarity
- **Multi-pass review** - reviews groups separately, aggregates with voting
- No compression - just partitioning

**OpenHands:**
- **Event compression** - reduces all history types (not just diffs)
- **Single agent** - one conversation thread
- General-purpose (not just code review)

**Similarity:** Both use structured summaries  
**Difference:** Sweep summarizes per review group; OpenHands summarizes per time window

---

### OpenHands Unique Features

1. **Persistent summaries in event stream** - summaries are first-class events, not prompt engineering
2. **Condenser pipeline** - composable compression strategies
3. **Unhandled condensation requests** - agents can request compression explicitly
4. **Metadata tracking** - rich diagnostics on what was compressed and why
5. **Vision-aware compression** - specialized handling for screenshots

---

## Recommendations

### For AI Review Service: Borrow OpenHands' Patterns

**Recommendation 1: Implement Event-Based Architecture**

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

**Why:** Event-based history is easier to compress, replay, and debug than raw message arrays.

---

**Recommendation 2: Use LLM Summarization for Multi-Pass Review**

**Scenario:** Reviewing a large PR with 50+ files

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

**Usage:**
- Review files 1-10 → generate review
- Summarize reviews 1-10 → summary A
- Review files 11-20 → generate review (include summary A in context)
- Summarize all → final summary
- Present final summary + per-file details

**Benefit:** Keep token usage constant regardless of PR size.

---

**Recommendation 3: Implement CondenserPipeline**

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

**Advantage:** Flexible, testable, composable.

---

**Recommendation 4: Track Task State in Summaries**

**Borrow OpenHands' structured summary format:**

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

**Store in event stream:**

```python
class ReviewSummaryEvent(ReviewEvent):
    type = "summary"
    summarized_events: list[int]  # Which events this summarizes
    template_data: dict[str, Any]  # Structured data
```

**On next review batch:**
- Load most recent `ReviewSummaryEvent`
- Extract `CRITICAL_ISSUES` and `CODE_PATTERNS`
- Include in context for consistency

---

**Recommendation 5: Implement Adaptive Condensation**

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

### Implementation Phases

**Phase 1: Basic Event Storage (Week 1)**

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

**Phase 2: Simple Condensation (Week 2)**

```python
class TruncationCondenser:
    def condense(self, events: list[ReviewEvent], keep_recent: int = 20):
        if len(events) <= keep_recent:
            return events
        
        # Keep first (system/user request) + recent
        return events[:2] + events[-keep_recent:]
```

**Phase 3: LLM Summarization (Week 3)**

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

**Phase 4: Pipeline Integration (Week 4)**

```python
condenser = CondenserPipeline([
    LargeFileCondenser(max_lines=300),
    LLMReviewCondenser(llm, keep_recent=20),
])

condensed = condenser.condense(review_history.events)
```

---

### Recommended Tech Stack

**Event storage:**
- **Pydantic** - Event schemas with validation
- **SQLite** or **Redis** - Persistent event storage

**Summarization:**
- **LiteLLM** - Unified LLM interface (same as OpenHands)
- **tiktoken** - Token counting

**Compression:**
- **zstandard** - Compress large observations before storage
- **msgpack** - Serialize events efficiently

**Metrics:**
- Track compression ratio: `original_events / final_events`
- Track token savings: `original_tokens - compressed_tokens`
- Track summary quality: User feedback on whether key issues were preserved

---

### Testing Strategy

**Unit tests:**
- `View.from_events()` correctly filters forgotten events
- Condensers trigger at correct thresholds
- Summaries preserve task-critical information

**Integration tests:**
- Full pipeline: events → condense → format → LLM
- Token budget enforcement (never exceed limit)
- Long session simulation (1000+ events)

**Regression tests:**
- Save event sequences that caused issues
- Replay through condenser pipeline
- Verify no information loss for critical events

---

**Cross-references:**
- [agentic-review-context-building.md](./agentic-review-context-building.md#comparison--design-patterns) - Context building comparison
- [agentic-review-evidence-agent.md](./agentic-review-evidence-agent.md#design-patterns-for-evidence-collection) - Evidence pipeline patterns
- [reading-plan-openhands.md](./reading-plan-openhands.md) - Detailed code reading guide
