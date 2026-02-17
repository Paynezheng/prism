# 技能与路由实现分析（Skills & Routing Implementation Analysis）

**目的：**理解成熟开源 agent 如何发现（discover）、路由（route）并执行（execute）专用技能/工具（skills/tools）。

**分析来源：**
- Cline：以 `SKILL.md` 为中心的声明式技能系统
- Continue：技能即工具（skills-as-tools）+ slash commands
- Aider：通过模式切换与命令路由实现的指令分发
- PR-Agent：配置驱动的行为（webhook 事件触发 + TOML 配置）

**Commit 参考：**见 [oss-repos-lock.md](./oss-repos-lock.md)

---

## 目录

1. [概述](#概述)
2. [Cline：SKILL.md 发现系统](#cline-skillmd-发现系统)
3. [Continue：技能即工具（Skills as Tools）](#continue技能即工具skills-as-tools)
4. [Aider：命令路由](#aider命令路由)
5. [PR-Agent：配置驱动的行为](#pr-agent配置驱动的行为)
6. [路由模式](#路由模式)
7. [技能组合与冲突消解](#技能组合与冲突消解)
8. [对 AI Review 服务的建议](#对-ai-review-服务的建议)

---

## 概述

**技能与路由（skills and routing）**让 agent 能够以“专用能力模块”的方式处理更细分、更专业的任务。典型拆解为四个环节：

1. **技能发现（skill discovery）**：系统如何知道有哪些能力可用
2. **意图路由（intent routing）**：如何把用户请求匹配到正确的技能/工具
3. **执行分发（execution dispatch）**：如何以正确参数调用能力，并处理返回值
4. **冲突消解（conflict resolution）**：当多个技能都匹配或边界模糊时怎么办

**常见实现路径：**

| 路径 | 项目 | 发现（Discovery） | 路由（Routing） | 执行（Execution） |
|---|---|---|---|---|
| **声明式规范** | Cline | 扫描 `SKILL.md` | 描述匹配 | 按需加载 |
| **命令注册表** | Aider | introspection（`cmd_*`） | 前缀匹配 | 方法分发 |
| **Slash commands** | Continue | 配置数组 | 命令名匹配 | 注册的 handler |
| **配置驱动** | PR-Agent | TOML settings | 事件触发 | Webhook 路由 |

**跨项目的共性模式：**

- **惰性加载（lazy loading）**：启动时只注册元信息，真正执行时才加载完整内容
- **优先级/前置规则（precedence rules）**：多个候选时，按“精确匹配 > 前缀 > 语义相似”或按 source 优先级决策
- **上下文约束（context requirements）**：技能声明适用范围（文件类型、模式、权限、可用工具）以减少误路由

---

## Cline：SKILL.md 发现系统

**哲学：**技能就是一个目录 + 声明式的 `SKILL.md`。系统启动时扫描并收集技能元信息；当某个请求命中时，再按需加载技能全文（和相关资源文件）。

### 目录扫描机制（Directory Scan Mechanism）

Source: `cline/src/core/storage/disk.ts:195-205`

```typescript
export function getSkillsDirectoriesForScan(cwd: string): SkillsScanDirectory[] {
  return [
    // Project-local skills (higher precedence)
    { path: path.join(cwd, ".clinerule/skills"), source: "project" },
    { path: path.join(cwd, ".cline/skills"), source: "project" },
    { path: path.join(cwd, ".claude/skills"), source: "project" },
    { path: path.join(cwd, ".agents/skills"), source: "project" },
    
    // Global skills (lower precedence)
    { path: getClineSkillsDirectoryPath(), source: "global" },  // ~/.cline/skills
    { path: getAgentSkillsDirectoryPath(), source: "global" },  // ~/.agents/skills
  ];
}
```

**优先级：**项目级 skill 会覆盖同名的全局 skill。

### SKILL.md 结构（Structure）

**必需的 frontmatter：**

```markdown
---
name: pr-review-security
description: Perform security-focused code review on pull requests
---

# Security Review Skill

## Core Checks
1. Check for hardcoded credentials
2. Validate input sanitization
3. Review authorization logic
...
```

**元信息 vs. 指令正文：**

| 组成部分 | 何时加载 | token 成本 | 用途 |
|---|---|---:|---|
| `name` + `description` | 启动时（总是） | ~100 tokens/skill | 意图匹配 |
| 正文内容 | 激活时 | <5k tokens | 执行指导 |
| 绑定文件（`docs/`、`scripts/`） | 被引用时 | 不限 | 资源/工具 |

**Source:** `cline/docs/customization/skills.mdx:18-24`

### 渐进式加载（Progressive Loading）

**Step 1：启动时注册所有技能（只注册元数据）**

```typescript
// Pseudocode based on proto/cline/file.proto:297-298
interface SkillMetadata {
  name: string;
  description: string;  // Description from SKILL.md frontmatter
  path: string;         // Full path to SKILL.md file
  enabled: boolean;     // User toggle
}

const availableSkills: SkillMetadata[] = await scanAllSkillsDirectories();
```

**Step 2：把技能描述注入 system prompt，供模型做匹配**

Source: `cline/src/core/prompts/system-prompt/components/skills.ts:14-21`

```typescript
const skillsSection = `
## SKILLS

The following skills provide specialized instructions for specific tasks.
When a user's request matches a skill description, use the use_skill tool to load and activate the skill.

Available skills:
${availableSkills.map(s => `- **${s.name}**: ${s.description}`).join('\n')}

To activate a skill:
1. Identify which skill matches the user's request
2. Call use_skill with the skill_name parameter set to the exact skill name
`;
```

**Step 3：当需要时，LLM 调用 `use_skill` tool**

Source: `cline/src/core/prompts/system-prompt/tools/use_skill.ts:10-12`

```typescript
{
  name: "use_skill",
  description: 
    "Load and activate a skill by name. Skills provide specialized instructions for specific tasks. " +
    "Use this tool ONCE when a user's request matches one of the available skill descriptions. " +
    "After activation, follow the skill's instructions directly - do not call use_skill again.",
  parameters: [{
    name: "skill_name",
    required: true,
    instruction: "The name of the skill to activate (must match exactly one of the available skill names)",
  }],
}
```

**Step 4：加载技能正文并注入上下文**

```typescript
// Pseudocode
async function executeUseSkill(skillName: string) {
  const skill = availableSkills.find(s => s.name === skillName);
  if (!skill) throw new Error(`Skill not found: ${skillName}`);
  
  const content = await fs.readFile(skill.path, 'utf8');
  const { frontmatter, body } = parseMarkdown(content);
  
  // Inject into conversation context
  return {
    role: "system",
    content: `You have activated the '${skillName}' skill. Follow these instructions:\n\n${body}`
  };
}
```

### Skill 打包：Docs & Scripts

**问题：**技能往往需要配套的脚本、模板、说明文档。

**方案：**把这些文件放在 skill 目录下（`docs/`、`scripts/`、`templates/`），并在 `SKILL.md` 中引用。

**示例结构：**

```
aws-deploy/
├── SKILL.md
├── docs/
│   ├── environments.md
│   └── rollback-guide.md
├── scripts/
│   └── validate-config.sh
└── templates/
    └── cloudformation.yaml
```

**SKILL.md 引用方式：**

```markdown
---
name: aws-deploy
description: Deploy applications to AWS using CDK
---

## Deployment Steps

1. Validate configuration: Run `bash scripts/validate-config.sh`
2. For environment details, see [environments.md](docs/environments.md)
3. Use the CloudFormation template in `templates/cloudformation.yaml`
...
```

**执行时：**Cline 会在技能指令要求时，通过 `read_file` 工具读取这些引用文件。

**Source:** `cline/docs/customization/skills.mdx:162-220`

### Skill 开关与管理

**用户控制：**

- 无需删除即可启用/禁用
- UI 查看所有已发现技能
- 基于模板快速创建新技能

**动机：**避免“技能污染上下文”。例如部署技能在日常本地开发对话中应该保持休眠。

**Source:** `cline/docs/customization/skills.mdx:85-87`

---

## Continue：技能即工具（Skills as Tools）

**哲学：**Continue 的 skills 主要以 slash commands（`/`）呈现：既可以由用户直接输入触发，也可以在某些模式下作为 LLM tool 被模型自主调用。

### Slash Command Registry

Source: `continue/core/config/load.ts:176-198`

```typescript
// Merge slash commands from multiple sources
const slashCommands: SlashCommandWithSource[] = [];

// 1. User-defined commands from config
for (const command of initial.slashCommands || []) {
  const newCommand = slashCommandFromPromptFile(command, ...);
  if (newCommand) {
    slashCommands.push(newCommand);
  }
}

// 2. Custom commands (legacy)
for (const command of initial.customCommands || []) {
  slashCommands.push(convertCustomCommandToSlashCommand(command));
}

// 3. Built-in commands
for (const command of builtInSlashCommands) {
  slashCommands.push(slashCommand);
}

return { slashCommands, ... };
```

**优先级：**User-defined → Custom → Built-in（first match wins）。

### 内置 Slash Commands（Built-in）

Source: `continue/extensions/cli/src/slashCommands.ts`

**命令 handler 签名：**

```typescript
type CommandHandler = (
  args: string[],
  assistant: AssistantConfig,
  remoteUrl?: string,
  options?: { isRemoteMode?: boolean },
) => Promise<SlashCommandResult> | SlashCommandResult;
```

**示例实现：**

```typescript
async function handleHelp(_args: string[], _assistant: AssistantConfig) {
  const helpMessage = [
    chalk.bold("Keyboard Shortcuts:"),
    "",
    chalk.white("Available Commands:"),
    `  Type ${chalk.cyan("/")} to see available slash commands`,
    `  Type ${chalk.cyan("!")} followed by a command to execute bash directly`,
  ].join("\n");
  return { output: helpMessage };
}

async function handleLogin() {
  try {
    const newAuthState = await services.auth.login();
    await reloadService(SERVICE_NAMES.AUTH);
    return {
      exit: false,
      output: "Login successful! All services updated automatically.",
    };
  } catch (error: any) {
    return {
      exit: false,
      output: `Login failed: ${error.message}`,
    };
  }
}

async function handleWhoami() {
  const authed = await isAuthenticated();
  if (authed) {
    const config = loadAuthConfig();
    if (config && isAuthenticatedConfig(config)) {
      return { output: `Logged in as ${config.userEmail || config.userId}` };
    }
  }
  return { output: "Not logged in" };
}
```

**常见命令：**
- `/help` - 显示快捷键与命令
- `/login` - 认证登录
- `/logout` - 退出登录
- `/whoami` - 显示当前用户
- `/info` - 显示项目/会话信息
- `/diff` - 显示变更
- `/exit` - 退出

Source: `continue/extensions/cli/src/slashCommands.ts:18-100`

### 自定义 Slash Commands（用户定义）

**配置 schema：**

```typescript
{
  "slashCommands": [
    {
      "name": "test",
      "description": "Run tests on the selected code",
      "prompt": "Write unit tests for the following code:\n\n{{{ input }}}\n\nUse pytest framework."
    }
  ]
}
```

**插值变量（Interpolation variables）：**
- `{{{ input }}}` - 用户选中的代码或输入内容
- `{{{ language }}}` - 当前文件语言
- `{{{ filepath }}}` - 当前文件路径
- `{{{ codebase }}}` - 全仓库上下文

**高级用法：带 run 函数的自定义命令**

```javascript
{
  "slashCommands": [
    {
      "name": "commit",
      "description": "Generate a commit message",
      "run": async (sdk) => {
        const diff = await sdk.ide.getDiff();
        const message = await sdk.llm.complete(
          `Generate a commit message for:\n${diff}`
        );
        await sdk.ide.setGitMessage(message);
      }
    }
  ]
}
```

Source: `continue/docs/reference/json-reference.mdx:285-408`

### Slash Command 路由（Routing）

**CLI 入口：**

```typescript
export async function handleSlashCommands(
  input: string,
  assistant: AssistantConfig
): Promise<SlashCommandResult | null> {
  const trimmed = input.trim();
  
  // Parse command and arguments
  const [commandName, ...args] = trimmed.split(/\s+/);
  
  // Find handler
  const allCommands = getAllSlashCommands();
  const handler = allCommands[commandName];
  
  if (!handler) {
    return null;  // Not a slash command
  }
  
  // Execute
  return await handler(args, assistant);
}
```

**在 chat loop 中使用：**

```typescript
async function processUserInput(input: string) {
  if (input.startsWith("/")) {
    const result = await handleSlashCommands(input, assistant);
    if (result) {
      console.log(result.output);
      if (result.exit) process.exit(0);
      return;
    }
  }
  
  // Not a command, treat as chat message
  await sendToLLM(input);
}
```

Source: `continue/extensions/cli/src/slashCommands.ts:18-100`

### 技能作为 LLM Tools（vs. 用户命令）

Continue 里有些 slash command（或相邻能力）既可以做“用户命令”，也可以作为“模型可调用的 tool”。

```typescript
{
  "tools": [
    {
      "type": "function",
      "function": {
        "name": "run_terminal_command",
        "description": "Execute a terminal command",
        "parameters": {
          "type": "object",
          "properties": {
            "command": { "type": "string" }
          }
        }
      }
    }
  ]
}
```

**何时使用：**
- **用户 slash commands**：用户输入 `/test` 来触发动作
- **LLM tools**：模型自主调用 `run_terminal_command("npm test")`

**安全性：**终端命令的安全评估见 [agentic-review-evidence-agent.md](./agentic-review-evidence-agent.md#终端命令安全continue)。

---

## Aider：命令路由

**哲学：**Aider 把“命令”实现为类方法，并通过 introspection 自动发现。路由规则以简单的前缀匹配为主，并在歧义时给出明确错误。

### 约定式注册（Convention-Based Registration）

**规则：**任何以 `cmd_` 开头的方法都会成为一个 slash command。

Source: `aider/aider/commands.py:276-284`

```python
def get_commands(self):
  commands = []
  for attr in dir(self):
    if not attr.startswith("cmd_"):
      continue
    cmd = attr[4:]  # Strip "cmd_" prefix
    cmd = cmd.replace("_", "-")  # Underscores → hyphens
    commands.append("/" + cmd)
  return commands
```

**命令定义示例：**

```python
class Commands:
  def cmd_add(self, args):
    "Add files to the chat so aider can edit them or review them in detail"
    # implementation...

  def cmd_drop(self, args):
    "Remove files from the chat session"
    # implementation...

  def cmd_help(self, args):
    "Ask questions about aider"
    # implementation...

  def cmd_model(self, args):
    "Switch the Main Model to a new LLM"
    # implementation...
    
  def cmd_read_only(self, args):
    "Add files in read-only mode"
    # implementation...
```

**docstring 即描述：**docstring 的第一行会成为命令帮助文本。

**命名映射：**`cmd_read_only` → `/read-only`。

### 命令分发流程（Command Dispatch Flow）

**1) 用户输入预处理**

Source: `aider/aider/coders/base_coder.py:912-922`

```python
def preproc_user_input(self, inp):
  if not inp:
    return

  # Check if it's a command
  if self.commands.is_command(inp):
    return self.commands.run(inp)
    
  # Not a command - process as chat message
  self.check_for_file_mentions(inp)
  inp = self.check_for_urls(inp)
  return inp
```

**2) 命令识别**

Source: `aider/aider/commands.py:267-268`

```python
def is_command(self, inp):
  return inp[0] in "/!"  # Slash commands or ! for shell
```

**3) 主分发逻辑**

Source: `aider/aider/commands.py:310-330`

```python
def run(self, inp):
  # Special case: ! prefix runs shell commands
  if inp.startswith("!"):
    self.coder.event("command_run")
    return self.do_run("run", inp[1:])

  # Parse command and find matches
  res = self.matching_commands(inp)
  if res is None:
    return
  matching_commands, first_word, rest_inp = res
    
  # Execute if exactly one match
  if len(matching_commands) == 1:
    command = matching_commands[0][1:]  # Strip leading /
    self.coder.event(f"command_{command}")
    return self.do_run(command, rest_inp)
    
  # Execute if exact match among multiple
  elif first_word in matching_commands:
    command = first_word[1:]
    self.coder.event(f"command_{command}")
    return self.do_run(command, rest_inp)
    
  # Ambiguous or invalid
  elif len(matching_commands) > 1:
    self.io.tool_error(f"Ambiguous command: {', '.join(matching_commands)}")
  else:
    self.io.tool_error(f"Invalid command: {first_word}")
```

**4) 前缀匹配 + 歧义检测**

Source: `aider/aider/commands.py:300-308`

```python
def matching_commands(self, inp):
  words = inp.strip().split()
  if not words:
    return

  first_word = words[0]
  rest_inp = inp[len(words[0]):].strip()

  all_commands = self.get_commands()
  matching_commands = [cmd for cmd in all_commands if cmd.startswith(first_word)]
  return matching_commands, first_word, rest_inp
```

**5) 执行与错误处理**

Source: `aider/aider/commands.py:286-298`

```python
def do_run(self, cmd_name, args):
  cmd_name = cmd_name.replace("-", "_")  # Convert hyphens back to underscores
  cmd_method_name = f"cmd_{cmd_name}"
  cmd_method = getattr(self, cmd_method_name, None)
    
  if not cmd_method:
    self.io.tool_output(f"Error: Command {cmd_name} not found.")
    return

  try:
    return cmd_method(args)
  except ANY_GIT_ERROR as err:
    self.io.tool_error(f"Unable to complete {cmd_name}: {err}")
```

### 路由规则与优先级（Routing Rules & Precedence）

**1) 前缀匹配允许缩写（但必须不歧义）**

```python
# All valid for /add:
/add file.py
/ad file.py   # Unambiguous prefix

# Invalid (ambiguous):
/a file.py    # Could be /add, /ask, /architect
```

**结果：**若歧义，报错并列出所有匹配命令。

**2) 精确匹配优先于前缀匹配**

如果同时存在 `/test` 与 `/test-all`：
- `/test` → 执行 `/test`（精确命中）
- `/test-` → 执行 `/test-all`（唯一匹配）
- `/tes` → 歧义错误

**3) Shell 命令特判（`!` 前缀）**

```python
!ls -la           # Runs shell command via cmd_run
!/bin/bash -c ... # Runs shell command
```

会在普通命令分发之前处理。

**4) 通过异常进行模式切换**

有些命令不是“做一件事”，而是“切换 agent 模式（mode）”：

```python
class SwitchCoder(Exception):
  def __init__(self, placeholder=None, **kwargs):
    self.kwargs = kwargs
    self.placeholder = placeholder

# In a command:
def cmd_architect(self, args):
  "Switch to architect mode"
  raise SwitchCoder(coder_class=ArchitectCoder)
```

异常会向上冒泡到主循环，由主循环重建 coder 来实现模式切换。

### 命令表（示例）

基于上述 introspection 机制，Aider 常见命令包括：

| Command | Method | Description |
|---------|--------|-------------|
| `/add` | `cmd_add` | Add files to the chat |
| `/drop` | `cmd_drop` | Remove files from the chat |
| `/help` | `cmd_help` | Ask questions about aider |
| `/diff` | `cmd_diff` | Display diff of pending changes |
| `/undo` | `cmd_undo` | Undo last git commit |
| `/commit` | `cmd_commit` | Commit edits to repo |
| `/clear` | `cmd_clear` | Clear chat history |
| `/model` | `cmd_model` | Switch to a different LLM |
| `/ask` | `cmd_ask` | Ask questions without editing |
| `/code` | `cmd_code` | Switch to code mode (request edits) |
| `/architect` | `cmd_architect` | Switch to architect mode |
| `/voice` | `cmd_voice` | Record voice input |
| `/web` | `cmd_web` | Scrape a webpage and add to context |
| `/git` | `cmd_git` | Run a git command |
| `/run` | `cmd_run` | Run a shell command |
| `/read-only` | `cmd_read_only` | Add files in read-only mode |
| `/chat-mode` | `cmd_chat_mode` | Set chat mode (code/ask/architect) |

### 自动补全（Autocompletion）

**Tab 补全命令与参数：**

Source: `aider/aider/io.py:170-200`

```python
def get_command_completions(self, document, complete_event, text, words):
  # If typing the command itself
  if len(words) == 1 and not text[-1].isspace():
    partial = words[0].lower()
    candidates = [cmd for cmd in self.command_names if cmd.startswith(partial)]
    for candidate in sorted(candidates):
      yield Completion(candidate, start_position=-len(words[-1]))
    return
    
  # If typing arguments, call command-specific completer
  command = words[0]
  completer_method = f"completions_{command[1:].replace('-', '_')}"
  ...
```

**按命令自定义 completer：**

```python
def completions_add(self):
  """Return list of files for /add command"""
  return list(self.coder.get_all_relative_files())

def completions_drop(self):
  """Return list of currently added files"""
  return list(self.coder.abs_fnames)
```

---

## PR-Agent：配置驱动的行为

**哲学：**在 PR-Agent 里，“skills”不是用户输入的命令表，而是由 webhook 事件触发的自动行为，并由 TOML 配置文件决定执行哪些命令与参数。

### 事件驱动的命令分发（Event-Based Command Dispatch）

Source: `pr_agent/servers/github_app.py:403-414`

```python
async def _perform_auto_commands_github(commands_conf, agent, body, api_url, log_context):
  if commands_conf == "pr_commands" and get_settings().config.disable_auto_feedback:
    get_logger().info(f"Auto feedback is disabled, skipping auto commands for PR {api_url=}")
    return

  # Load commands from config
  commands = get_settings().get(f"github_app.{commands_conf}")
  if not commands:
    get_logger().info(f"New PR, but no auto commands configured")
    return

  # Execute each configured command
  for command in commands:
    new_command = f"/{command}"
    get_logger().info(f"{commands_conf}. Performing auto command '{new_command}', for {api_url=}")
    await agent.handle_request(api_url, new_command)
```

这等价于：**配置里写什么命令，事件发生时就按顺序执行什么命令**。

### Webhook 事件路由（Webhook Event Routing）

Source: `pr_agent/servers/github_app.py:350-390`

```python
async def handle_request(body: Dict[str, Any], event: str):
  """
  Handle incoming GitHub webhook requests.

  Args:
    body: The request body.
    event: The GitHub event type (e.g. "pull_request", "issue_comment").
  """
  action = body.get("action")  # "created", "opened", "synchronize", etc.
    
  # Route to appropriate handler
  if action == 'created':
    # Comment on PR
    await handle_comments_on_pr(body, event, sender, sender_id, action, log_context, agent)
    
  elif event == 'pull_request' and action in ['opened', 'reopened', 'ready_for_review']:
    # New PR opened
    await handle_new_pr_opened(body, event, sender, sender_id, action, log_context, agent)
    
  elif event == 'pull_request' and action == 'synchronize':
    # New commits pushed to PR
    await handle_push_trigger_for_new_commits(body, event, sender, sender_id, action, log_context, agent)
    
  elif event == 'pull_request' and action == 'closed':
    # PR merged/closed
    handle_closed_pr(body, event, action, log_context)
    
  else:
    get_logger().info(f"event {event=} action {action=} does not require any handling")
```

**Event → Command 映射：**

| Event | Action | Commands Config Key | Typical Commands |
|-------|--------|---------------------|------------------|
| `pull_request` | `opened` | `github_app.pr_commands` | `/describe`, `/review` |
| `pull_request` | `synchronize` | `github_app.push_commands` | `/review` (incremental) |
| `issue_comment` | `created` | (parse comment body) | `/ask`, `/improve`, `/update-changelog` |
| `pull_request` | `closed` | (none) | (analytics only) |

### 配置层级（Configuration Hierarchy）

**自动命令配置：**

```toml
# configuration.toml (global defaults)
[github_app]
pr_commands = ["/describe", "/review --pr_reviewer.num_code_suggestions=0"]
push_commands = ["/review"]
handle_pr_actions = ["opened", "reopened", "ready_for_review"]
handle_push_trigger = true
push_trigger_ignore_merge_commits = true
```

**按仓库覆盖（Per-repo override）：**

```toml
# in repo: pyproject.toml
[tool.pr_agent.github_app]
pr_commands = ["/describe", "/generate-labels"]  # Custom for this repo
push_commands = []  # Disable auto-review on push
```

**另见：**配置加载与 prompts 细节见 [agentic-review-evidence-agent.md](./agentic-review-evidence-agent.md#pr-agent提示词与配置架构)。

### 从评论解析命令（Command Parsing from Comments）

当用户评论 `/ask how does this work?` 时，PR-Agent 会解析并执行该命令：

Source: `pr_agent/servers/github_app.py:80-100`

```python
async def handle_comments_on_pr(body, event, sender, sender_id, action, log_context, agent):
  comment_body = body.get("comment", {}).get("body")
    
  # Ignore non-command comments
  if comment_body and not comment_body.lstrip().startswith("/"):
    # Special case: /ask embedded in quoted image
    if '/ask' in comment_body and comment_body.strip().startswith('> ![image]'):
      # Reformat to put command first
      comment_body_split = comment_body.split('/ask')
      comment_body = '/ask' + comment_body_split[1] + ' \n' + comment_body_split[0].strip().lstrip('>')
    else:
      get_logger().info("Ignoring comment not starting with /")
      return {}
    
  # Execute command
  api_url = body["issue"]["pull_request"]["url"]
  provider = get_git_provider_with_context(pr_url=api_url)
  await agent.handle_request(
    api_url,
    comment_body,
    notify=lambda: provider.add_eyes_reaction(comment_id)
  )
```

**可用命令示例：**
- `/review` - 全量 PR review
- `/describe` - 生成 PR 描述
- `/improve` - 生成改进建议
- `/ask <question>` - 针对 PR 的问答
- `/update-changelog` - 更新 CHANGELOG.md
- `/generate-labels` - 建议 PR labels
- `/similar-issue` - 查找相似 issue

**命令路由：**PR-Agent 的 `PRAgent.handle_request()` 负责解析命令字符串并分发到具体工具类（例如 `PRReviewer`、`PRDescription`、`PRCodeSuggestions`）。

### 路由前的过滤（Filter Logic Before Routing）

PR-Agent 在执行命令前会做过滤/准入：

**1) 资格校验（authentication/licensing）**

```python
if get_identity_provider().verify_eligibility("github", sender_id, api_url) is not Eligibility.NOT_ELIGIBLE:
  await agent.handle_request(...)
else:
  get_logger().info(f"User {sender=} is not eligible")
```

**2) Bot 过滤**

```python
if get_settings().get("GITHUB_APP.IGNORE_BOT_PR", False) and sender_type == "Bot":
  get_logger().info(f"Ignoring PR from bot '{sender=}'")
  return
```

**3) 标题/label/分支过滤**

Source: `pr_agent/servers/github_app.py:280-356`

```python
def should_process_pr_logic(body) -> bool:
  pull_request = body.get("pull_request", {})
  title = pull_request.get("title", "")
  pr_labels = pull_request.get("labels", [])
  source_branch = pull_request.get("head", {}).get("ref", "")
  target_branch = pull_request.get("base", {}).get("ref", "")
    
  # Ignore specific repositories
  ignore_repos = get_settings().get("CONFIG.IGNORE_REPOSITORIES", [])
  if any(re.search(regex, repo_full_name) for regex in ignore_repos):
    return False
    
  # Ignore PRs with specific titles
  ignore_title_re = get_settings().get("CONFIG.IGNORE_PR_TITLE", [])
  if any(re.search(regex, title) for regex in ignore_title_re):
    return False
    
  # Ignore PRs with specific labels
  ignore_labels = get_settings().get("CONFIG.IGNORE_PR_LABELS", [])
  if any(label['name'] in ignore_labels for label in pr_labels):
    return False
    
  # Ignore PRs from/to specific branches
  ignore_source_branches = get_settings().get("CONFIG.IGNORE_PR_SOURCE_BRANCHES", [])
  ignore_target_branches = get_settings().get("CONFIG.IGNORE_PR_TARGET_BRANCHES", [])
  if any(re.search(regex, source_branch) for regex in ignore_source_branches):
    return False
  if any(re.search(regex, target_branch) for regex in ignore_target_branches):
    return False
    
  return True
```

**配置示例：**

```toml
[config]
ignore_repositories = ["org/deprecated-.*"]
ignore_pr_title = ["^\\[WIP\\]", "^\\[Draft\\]"]
ignore_pr_labels = ["skip-review", "auto-generated"]
ignore_pr_source_branches = ["renovate/.*", "dependabot/.*"]
ignore_pr_target_branches = ["production"]
```

### Skill = Tool 类

在 PR-Agent 里，“skills”更接近一组工具类：

- `PRReviewer` - Code review
- `PRDescription` - PR 描述生成
- `PRCodeSuggestions` - 改进建议
- `AskPRQuestion` - PR 问答
- `UpdateChangelog` - 更新变更日志

每个工具通常包含：
- `run()` - 主执行函数
- `pr_agent/settings/` 下的 prompt templates
- TOML 中对应的 config section

**示例路由：**

```python
# In PRAgent.handle_request()
if command.startswith("/review"):
  tool = PRReviewer(pr_url, args)
  await tool.run()
elif command.startswith("/describe"):
  tool = PRDescription(pr_url, args)
  await tool.run()
elif command.startswith("/ask"):
  tool = AskPRQuestion(pr_url, args)
  await tool.run()
...
```

---

## 路由模式

### 模式 1：按路径路由（Path-Based Routing）

**何时用：**不同技能针对不同目录/文件类型。

**Cline 示例（假设）：**

```typescript
function selectSkill(filePath: string, userQuery: string): string | null {
  if (filePath.endsWith('.tf') || filePath.endsWith('.tfvars')) {
  return 'terraform-iac';
  }
  if (filePath.includes('docker') || filePath.includes('Dockerfile')) {
  return 'docker-containerization';
  }
  if (filePath.includes('.github/workflows/')) {
  return 'github-actions';
  }
  
  // Fall back to LLM decision
  return null;
}
```

**用例：**用户编辑 `.tf` 文件时自动启用 Terraform 技能。

### 模式 2：按语言路由（Language-Based Routing）

**何时用：**技能与编译/测试/生态工具强绑定。

**Continue 示例（假设）：**

```typescript
{
  "slashCommands": [
  {
    "name": "test",
    "description": "Run tests",
    "run": async (sdk) => {
    const language = await sdk.ide.getLanguage();
        
    if (language === "python") {
      return await sdk.terminal.runCommand("pytest");
    } else if (language === "javascript") {
      return await sdk.terminal.runCommand("npm test");
    } else if (language === "go") {
      return await sdk.terminal.runCommand("go test ./...");
    }
    }
  }
  ]
}
```

**用例：**`/test` 根据当前文件语言自动选择测试命令。

### 模式 3：按风险路由（Risk-Based Routing / Command Security）

**何时用：**命令风险不同，需要不同的授权级别或直接阻断。

**Continue 的安全评估（示意）：**

```typescript
enum RiskLevel { LOW, MEDIUM, HIGH, CRITICAL }

function evaluateCommandRisk(command: string): RiskLevel {
  // CRITICAL: Destructive operations
  const killCommands = ["rm -rf /", "dd if=/dev/zero", "mkfs", "format"];
  if (killCommands.some(kc => command.includes(kc))) {
  return RiskLevel.CRITICAL;  // Block immediately
  }
  
  // HIGH: Dangerous patterns
  const dangerPatterns = [/rm\s+-rf\s+\//, /sudo\s+rm/, /\|\s*bash/];
  if (dangerPatterns.some(p => p.test(command))) {
  return RiskLevel.HIGH;  // Require approval
  }
  
  // LOW: Known safe commands
  const safeCommands = ["git ", "npm test", "pytest", "eslint"];
  if (safeCommands.some(sc => command.startsWith(sc))) {
  return RiskLevel.LOW;  // Auto-execute
  }
  
  return RiskLevel.MEDIUM;  // Default: ask user
}

// Routing logic
async function executeCommand(command: string) {
  const risk = evaluateCommandRisk(command);
  
  if (risk === RiskLevel.CRITICAL) {
  throw new Error("Blocked: Command is destructive");
  } else if (risk === RiskLevel.HIGH) {
  const approved = await askUser(`Approve dangerous command: ${command}?`);
  if (!approved) return;
  } else if (risk === RiskLevel.MEDIUM) {
  const approved = await askUser(`Run: ${command}?`);
  if (!approved) return;
  }
  // LOW: auto-execute
  
  return await runInTerminal(command);
}
```

**另见：**终端命令安全评估细节见 [agentic-review-evidence-agent.md](./agentic-review-evidence-agent.md#终端命令安全continue)

### 模式 4：按模式路由（Mode-Based Routing / Aider）

**何时用：**同一句输入在不同 mode 下意义不同。

**Aider 的 mode switching（概念）：**

```python
class Coder:
  def __init__(self, mode="code"):
    self.mode = mode  # "code", "ask", "architect"
    
  def process_input(self, inp):
    if self.mode == "code":
      # Expect user is asking for code changes
      return self.generate_edit_instructions(inp)
    elif self.mode == "ask":
      # Expect user is asking questions (no edits)
      return self.answer_question(inp)
    elif self.mode == "architect":
      # High-level design discussion
      return self.generate_architecture_guidance(inp)
```

**用户通过命令切换 mode：**
- `/code` - 切到代码编辑模式
- `/ask` - 切到问答模式
- `/architect` - 切到架构讨论模式

同一句 “how should we handle errors?”：
- **Code mode**：倾向生成 try/except 或具体 patch
- **Ask mode**：倾向解释最佳实践
- **Architect mode**：倾向讨论系统级错误处理架构

### 模式 5：优先级路由（Priority-Based Routing / Cline）

**何时用：**多个技能都能处理请求，但希望按优先级选“更合适的那一个”。

**假设的 skill priority：**

```typescript
interface SkillMetadata {
  name: string;
  description: string;
  priority: number;  // Higher = preferred
  requiredContext?: string[];
}

function selectBestSkill(
  query: string,
  availableSkills: SkillMetadata[]
): SkillMetadata | null {
  // Filter by context requirements
  const applicable = availableSkills.filter(skill =>
  !skill.requiredContext || 
  skill.requiredContext.every(ctx => hasContext(ctx))
  );
  
  // Score by description match
  const scored = applicable.map(skill => ({
  skill,
  score: semanticSimilarity(query, skill.description) + skill.priority / 100
  }));
  
  // Pick highest score
  scored.sort((a, b) => b.score - a.score);
  return scored[0]?.skill || null;
}
```

**示例：**
- `pr-review-security`（priority: 90）
- `pr-review-general`（priority: 50）

Query: "check for SQL injection" → 选择 `pr-review-security`。

### 模式 6：回退链（Fallback Chain）

**何时用：**主技能失败后，尝试更轻量/更鲁棒的替代技能。

**PR-Agent 的 model fallback 思路（映射到 skills）：**

```python
async def execute_skill_with_fallback(query, skills_chain):
  for skill in skills_chain:
    try:
      return await skill.execute(query)
    except ContextLengthError:
      # Try simpler skill
      continue
    except RateLimitError:
      # Wait and retry
      await asyncio.sleep(60)
      return await skill.execute(query)
    except Exception as e:
      logger.warning(f"Skill {skill.name} failed: {e}")
      # Try next skill
      continue
    
  raise Exception("All skills in chain failed")

# Usage
await execute_skill_with_fallback(
  "review PR for bugs",
  [
    FullPRReviewSkill(),      # Comprehensive but expensive
    QuickReviewSkill(),       # Lightweight, less thorough
    BasicSyntaxCheckSkill(),  # Fallback: just syntax
  ]
)
```

---

## 技能组合与冲突消解

### 问题：多个技能同时匹配

**场景：**用户说 “review this code for issues”。

可能匹配的技能：
1. `code-review-security` - 安全漏洞
2. `code-review-performance` - 性能问题
3. `code-review-style` - 风格/规范
4. `code-review-general` - 综合审查

因此系统必须定义“冲突消解策略”。

### 策略 1：精确匹配优先（Aider）

```python
def resolve_command(user_input, all_commands):
  matches = [cmd for cmd in all_commands if cmd.startswith(user_input)]
    
  # Exact match beats prefix match
  if user_input in matches:
    return user_input
    
  # Exactly one prefix match
  elif len(matches) == 1:
    return matches[0]
    
  # Ambiguous
  else:
    raise AmbiguousCommandError(matches)
```

**示例：**
- Input: `/test`
- Commands: `/test`, `/test-all`, `/test-watch`
- 结果：`/test`（精确匹配胜出）

### 策略 2：语义相似度排序（Cline）

```typescript
async function resolveBestSkill(
  query: string,
  candidates: Skill[]
): Promise<Skill> {
  const scores = await Promise.all(
  candidates.map(async skill => ({
    skill,
    score: await semanticSimilarity(query, skill.description)
  }))
  );
  
  scores.sort((a, b) => b.score - a.score);
  
  // If top two are very close, ask user
  if (scores.length > 1 && scores[0].score - scores[1].score < 0.1) {
  return await askUserToChoose(scores.slice(0, 3).map(s => s.skill));
  }
  
  return scores[0].skill;
}
```

当 top-1 与 top-2 分数很接近时，最稳妥的方式其实是“把歧义显式暴露给用户”，而不是强行猜测。

### 策略 3：技能组合（Orchestrated / Composition）

与其选一个，不如组合多个（并行执行 + 聚合输出）：

```python
async def multi_skill_review(pr_url):
  # Run skills in parallel
  results = await asyncio.gather(
    security_skill.review(pr_url),
    performance_skill.review(pr_url),
    style_skill.review(pr_url),
    return_exceptions=True
  )
    
  # Merge results
  merged = {
    "security": results[0] if not isinstance(results[0], Exception) else [],
    "performance": results[1] if not isinstance(results[1], Exception) else [],
    "style": results[2] if not isinstance(results[2], Exception) else [],
  }
    
  return aggregate_reviews(merged)
```

**Sweep 的 multi-pass review** 本质上就在用类似思路（按组/按文件/专项检查合并投票）。另见：[agentic-review-evidence-agent.md](./agentic-review-evidence-agent.md#多轮审查编排sweep)。

### 策略 4：用户配置优先（User Configuration Wins）

PR-Agent 的典型做法是：用户在 config 里显式写出命令链，系统就按顺序执行：

```toml
[github_app]
pr_commands = [
  "/describe --pr_description.add_original_user_description=false",
  "/review --pr_reviewer.require_all_tests_to_pass=true --pr_reviewer.num_code_suggestions=5",
]
```

**优点：**几乎没有歧义；“用户意图”比任何自动路由都更可靠。

### 策略 5：上下文过滤（Context-Based Filtering）

在匹配前先过滤不适用技能：

```typescript
function filterApplicableSkills(
  allSkills: Skill[],
  context: Context
): Skill[] {
  return allSkills.filter(skill => {
  // Filter by file type
  if (skill.fileTypes && !skill.fileTypes.includes(context.fileExtension)) {
    return false;
  }
    
  // Filter by mode
  if (skill.requiredMode && skill.requiredMode !== context.mode) {
    return false;
  }
    
  // Filter by permissions
  if (skill.requiresElevated && !context.hasElevatedPermissions) {
    return false;
  }
    
  return true;
  });
}

// Then disambiguate among filtered skills
const applicable = filterApplicableSkills(allSkills, currentContext);
const selected = disambiguate(query, applicable);
```

这能显著降低误路由与歧义（尤其在 skills 数量变多时）。

### 冲突示例：重名命令

**问题：**两个扩展都定义了 `/test`。

**Aider 的“隐式解法”：**只有一个 `Commands` 实例，因此不存在跨扩展冲突。

**Continue 的解法：**按 source 优先级合并，并按命令名去重（first wins）：

```typescript
// continue/core/config/load.ts
const slashCommands = [
  ...userDefinedCommands,      // Highest precedence
  ...customCommands,           // Middle
  ...builtInCommands,          // Lowest
];

// Deduplicate by name (first wins)
const deduped = [];
const seen = new Set<string>();
for (const cmd of slashCommands) {
  if (!seen.has(cmd.name)) {
  deduped.push(cmd);
  seen.add(cmd.name);
  }
}
```

**用户覆盖示例：**

```json
{
  "slashCommands": [
  {
    "name": "test",
    "description": "Custom test runner",
    "run": async (sdk) => {
    return await sdk.terminal.runCommand("./run-my-custom-tests.sh");
    }
  }
  ]
}
```

这会覆盖 built-in 的 `/test`。

### Skill 依赖

**问题：**某些技能需要先跑依赖技能（例如先测试再部署）。

**方案：**用依赖图（dependency graph）：

```typescript
interface Skill {
  name: string;
  dependsOn?: string[];
}

async function executeSkillWithDeps(
  skill: Skill,
  allSkills: Map<string, Skill>
): Promise<void> {
  // Execute dependencies first
  if (skill.dependsOn) {
  for (const depName of skill.dependsOn) {
    const dep = allSkills.get(depName);
    if (!dep) throw new Error(`Dependency not found: ${depName}`);
    await executeSkillWithDeps(dep, allSkills);
  }
  }
  
  // Execute skill
  await skill.execute();
}
```

---

## 对 AI Review 服务的建议

这一节把上面提炼的模式，映射为一个“可落地的迭代计划”。

### Phase 1：定义 Skill Interface（Week 1）

**目标：**建立统一的技能模型（metadata + execution）。

**推荐 schema：**

```python
from dataclasses import dataclass
from typing import List, Optional, Callable, Dict, Any

@dataclass
class SkillMetadata:
  name: str
  description: str
  version: str = "1.0"
  author: Optional[str] = None
    
  # Context requirements
  file_types: Optional[List[str]] = None  # [".py", ".js"]
  required_tools: Optional[List[str]] = None  # ["git", "pytest"]
  min_context_tokens: int = 0
  max_context_tokens: int = 8000
    
  # Routing hints
  priority: int = 50  # 0-100, higher = preferred
  keywords: Optional[List[str]] = None  # For fuzzy matching
    
  # Execution
  enabled: bool = True

@dataclass
class Skill:
  metadata: SkillMetadata
    
  async def can_handle(self, query: str, context: Dict[str, Any]) -> bool:
    """Return True if this skill can handle the query"""
    raise NotImplementedError
    
  async def execute(self, query: str, context: Dict[str, Any]) -> Any:
    """Execute the skill and return results"""
    raise NotImplementedError
```

**技能实现示例：**

```python
class SecurityReviewSkill(Skill):
  def __init__(self):
    self.metadata = SkillMetadata(
      name="security-review",
      description="Security-focused code review for PRs",
      file_types=[".py", ".js", ".ts", ".go"],
      keywords=["security", "vulnerability", "SQL injection", "XSS", "auth"],
      priority=80,
    )
    
  async def can_handle(self, query, context):
    # Check if query mentions security concerns
    security_terms = ["security", "vuln", "injection", "xss", "csrf", "auth"]
    return any(term in query.lower() for term in security_terms)
    
  async def execute(self, query, context):
    pr_url = context["pr_url"]
    evidence = context["evidence"]
        
    # Run security checks
    issues = []
    issues.extend(check_sql_injection(evidence))
    issues.extend(check_xss_vulnerabilities(evidence))
    issues.extend(check_auth_issues(evidence))
        
    return SecurityReviewResult(issues=issues)
```

### Minimal `.ai_review.yml` Proposal（config-first routing）

这是一个最小的“服务端取向”的配置 schema，符合我们提炼出来的模式：
`Router（选技能）→ Skills（产出 evidence/findings）→ Aggregator（合并+发布）`。

```yaml
# .ai_review.yml
router:
  - match:
    paths: ["db/migrations/**", "schema/**"]
  use: ["migration_safety"]

  - match:
    paths: ["services/payment/**"]
    labels_any: ["security"]
  use: ["authz_security", "secrets_scan"]

skills:
  migration_safety:
  priority: 100
  tools_allowed: ["git", "rg"]
  checks: ["backward_compatibility", "rollback_plan"]

  secrets_scan:
  priority: 90
  tools_allowed: ["git", "rg", "semgrep"]
  semgrep_ruleset: "p/secrets"

output:
  schema: "findings_v1"
  require_evidence: true
  max_findings: 20
```

关键设计点：
- 尽量优先使用确定性信号（paths、labels、language、CODEOWNERS）再考虑 fuzzy/语义匹配。
- 每个 skill 强制 tool allowlist + 超时；工具输出作为 evidence 输入 aggregator。
- 冲突消解用 `priority` + 证据强度；若仍不明确，显式标记“需要人工确认”。

### Phase 2：实现 Discovery（Week 2）

借鉴 Cline 的渐进式加载：

**Step 1：启动时扫描并注册 skills**

```python
class SkillRegistry:
  def __init__(self):
    self.skills: Dict[str, Skill] = {}
    
  def scan_directories(self, directories: List[str]):
    for dir_path in directories:
      for skill_file in glob(f"{dir_path}/**/skill.py"):
        skill = self._load_skill_module(skill_file)
        if skill:
          self.register(skill)
    
  def register(self, skill: Skill):
    name = skill.metadata.name
    if name in self.skills:
      logger.warning(f"Skill {name} already registered, skipping")
    else:
      self.skills[name] = skill
      logger.info(f"Registered skill: {name}")
    
  def _load_skill_module(self, file_path: str) -> Optional[Skill]:
    # Load Python module dynamically
    spec = importlib.util.spec_from_file_location("skill", file_path)
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
        
    # Instantiate skill class
    skill_class = getattr(module, "Skill", None)
    return skill_class() if skill_class else None
```

**Step 2：把 skills 元信息注入 prompts**

```python
def build_system_prompt(registry: SkillRegistry) -> str:
  skills_section = "\n## Available Skills\n\n"
  for skill in registry.skills.values():
    if skill.metadata.enabled:
      skills_section += f"- **{skill.metadata.name}**: {skill.metadata.description}\n"
    
  return BASE_SYSTEM_PROMPT + skills_section
```

### Phase 3：实现 Routing（Week 3）

借鉴 Aider 的歧义消解逻辑：

**Step 1：找到候选技能**

```python
async def find_matching_skills(
  query: str,
  context: Dict[str, Any],
  registry: SkillRegistry
) -> List[Skill]:
  matching = []
    
  for skill in registry.skills.values():
    if not skill.metadata.enabled:
      continue
        
    if await skill.can_handle(query, context):
      matching.append(skill)
    
  return matching
```

**Step 2：消歧（Disambiguate）**

```python
async def select_best_skill(
  query: str,
  candidates: List[Skill]
) -> Skill:
  if len(candidates) == 0:
    raise NoSkillFoundError(f"No skill can handle: {query}")
    
  if len(candidates) == 1:
    return candidates[0]
    
  # Score by priority + keyword match
  scored = []
  for skill in candidates:
    score = skill.metadata.priority
        
    # Boost if query contains skill keywords
    if skill.metadata.keywords:
      keyword_matches = sum(
        1 for kw in skill.metadata.keywords
        if kw.lower() in query.lower()
      )
      score += keyword_matches * 10
        
    scored.append((score, skill))
    
  scored.sort(key=lambda x: x[0], reverse=True)
    
  # If top two are close, ask user or return both
  if len(scored) > 1 and scored[0][0] - scored[1][0] < 5:
    logger.warning(f"Ambiguous skills: {[s.metadata.name for _, s in scored[:3]]}")
    # Could prompt user here
    
  return scored[0][1]
```

**Step 3：执行**

```python
async def handle_review_request(pr_url: str, user_query: str):
  # Gather evidence
  evidence = await gather_pr_evidence(pr_url)
    
  # Build context
  context = {
    "pr_url": pr_url,
    "evidence": evidence,
    "file_types": list(evidence.modified_files.keys()),
  }
    
  # Find skills
  matching_skills = await find_matching_skills(user_query, context, skill_registry)
    
  # Disambiguate
  skill = await select_best_skill(user_query, matching_skills)
    
  # Execute
  logger.info(f"Executing skill: {skill.metadata.name}")
  result = await skill.execute(user_query, context)
    
  return result
```

### Phase 4：加入 Slash Commands（Week 4）

借鉴 Continue 的 slash command 系统：

```python
class CommandRegistry:
  def __init__(self):
    self.commands: Dict[str, Callable] = {}
    
  def register(self, name: str, handler: Callable):
    self.commands[name] = handler
    
  async def execute(self, command_str: str, context: Dict[str, Any]):
    parts = command_str.split()
    cmd_name = parts[0].lstrip("/")
    args = parts[1:]
        
    handler = self.commands.get(cmd_name)
    if not handler:
      raise UnknownCommandError(f"Unknown command: /{cmd_name}")
        
    return await handler(args, context)

# Register commands
cmd_registry = CommandRegistry()

cmd_registry.register("review", lambda args, ctx: execute_skill("full-review", ctx))
cmd_registry.register("security", lambda args, ctx: execute_skill("security-review", ctx))
cmd_registry.register("describe", lambda args, ctx: execute_skill("pr-description", ctx))
```

**用户输入：**
```
/security
```

**系统路由到：**`security-review` 技能。

### Phase 5：加入组合编排（Week 5）

借鉴 Sweep 的多轮编排：

```python
async def orchestrated_review(pr_url: str):
  evidence = await gather_pr_evidence(pr_url)
  context = {"pr_url": pr_url, "evidence": evidence}
    
  # Run multiple skills in parallel
  results = await asyncio.gather(
    skill_registry.skills["security-review"].execute("", context),
    skill_registry.skills["performance-review"].execute("", context),
    skill_registry.skills["style-review"].execute("", context),
    return_exceptions=True
  )
    
  # Aggregate
  aggregated = {
    "security": results[0] if not isinstance(results[0], Exception) else [],
    "performance": results[1] if not isinstance(results[1], Exception) else [],
    "style": results[2] if not isinstance(results[2], Exception) else [],
  }
    
  return format_combined_review(aggregated)
```

### 推荐技术栈（Recommended Tech Stack）

**Skill 加载：**
- **importlib** - 动态加载技能模块
- **pydantic** - 校验 skill metadata
- **glob** / **pathlib** - 目录扫描

**Routing：**
- **rapidfuzz** - 描述/关键词的 fuzzy matching
- **sentence-transformers** - 语义相似度（可选，用于更高级路由）

**Execution：**
- **asyncio** - 并行执行多个技能
- **tenacity** - 失败重试

**Storage：**
- **Redis** - 缓存技能结果（例如 TTL 1 小时）
- **PostgreSQL** - 记录技能执行历史

### 测试策略（Testing Strategy）

**Unit tests：**
- skill metadata 解析
- 每个 skill 的 `can_handle()`
- 路由消歧逻辑（覆盖歧义 query）

**Integration tests：**
- query → 选 skill → 执行的全流程
- 命令解析（`/review` 路由到正确 skill）
- multi-skill composition

**Load tests：**
- 100 并发 skill 执行
- 验证 skill registry 不泄露内存
- 验证隔离性（一个 skill 失败不影响全局）

### 项目结构示例（Example Project Structure）

```
ai-review-service/
├── skills/
│   ├── __init__.py
│   ├── base.py                    # Skill base class
│   ├── security_review/
│   │   ├── skill.py               # SecurityReviewSkill
│   │   └── checkers.py
│   ├── performance_review/
│   │   └── skill.py
│   └── pr_description/
│       └── skill.py
├── routing/
│   ├── registry.py                # SkillRegistry
│   ├── matcher.py                 # find_matching_skills()
│   └── disambiguator.py           # select_best_skill()
├── commands/
│   ├── registry.py                # CommandRegistry
│   └── handlers.py                # /review, /security, etc.
├── orchestration/
│   └── multi_skill.py             # orchestrated_review()
└── main.py
```

### 需要监控的指标（Metrics to Track）

```python
# Skill usage
SKILL_INVOCATIONS = Counter("skill_invocations_total", labelnames=["skill_name"])
SKILL_EXECUTION_TIME = Histogram("skill_execution_seconds", labelnames=["skill_name"])
SKILL_FAILURES = Counter("skill_failures_total", labelnames=["skill_name", "error_type"])

# Routing
SKILL_DISAMBIGUATION_TIME = Histogram("skill_disambiguation_seconds")
AMBIGUOUS_QUERIES = Counter("ambiguous_queries_total")
NO_SKILL_FOUND = Counter("no_skill_found_total")

# Commands
COMMAND_USAGE = Counter("command_usage_total", labelnames=["command_name"])
```

---

**交叉参考：**
- [agentic-review-context-building.md](./agentic-review-context-building.md) - Context provider 模式
- [agentic-review-evidence-agent.md](./agentic-review-evidence-agent.md) - 证据收集与编排模式
