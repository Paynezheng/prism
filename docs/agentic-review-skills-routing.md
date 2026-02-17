# Skills & Routing Implementation Analysis

**Purpose:** Understand how advanced OSS agents discover, route, and execute specialized skills/tools.

**Source Projects:**
- Cline: SKILL.md declarative system
- Continue: Skills-as-tools with slash commands
- Aider: Command routing with mode switching
- PR-Agent: Configuration-driven behavior

**Commit References:** See [oss-repos-lock.md](./oss-repos-lock.md)

---

## Table of Contents

1. [Overview](#overview)
2. [Cline: SKILL.md Discovery System](#cline-skillmd-discovery-system)
3. [Continue: Skills as Tools](#continue-skills-as-tools)
4. [Aider: Command Routing](#aider-command-routing)
5. [PR-Agent: Config-Driven Behavior](#pr-agent-config-driven-behavior)
6. [Routing Patterns](#routing-patterns)
7. [Skill Composition & Conflict Resolution](#skill-composition--conflict-resolution)
8. [Recommendations for AI Review Service](#recommendations-for-ai-review-service)

---

## Overview

**Skills and routing** enable agents to handle specialized tasks through:

1. **Skill discovery**: How agents find available capabilities
2. **Intent routing**: Matching user requests to the right skill/tool
3. **Execution dispatch**: Invoking the selected capability with proper arguments
4. **Conflict resolution**: Handling overlapping or ambiguous skills

**Key approaches:**

| Approach | Project | Discovery | Routing | Execution |
|----------|---------|-----------|---------|-----------|
| **Declarative specs** | Cline | Scan `SKILL.md` files | Description matching | Load on-demand |
| **Command registry** | Aider | Introspection (`cmd_*`) | Prefix matching | Method dispatch |
| **Slash commands** | Continue | Config array | Name matching | Registered handlers |
| **Config-driven** | PR-Agent | TOML settings | Event triggers | Webhook routing |

**Common patterns:**

- **Lazy loading**: Skills are registered upfront (metadata) but loaded only when needed (content)
- **Precedence rules**: Handle conflicts when multiple skills match (exact match > prefix > fuzzy)
- **Context requirements**: Skills declare when they're applicable (file type, mode, permissions)

---

## Cline: SKILL.md Discovery System

**Philosophy:** Skills are directories with declarative `SKILL.md` files that provide on-demand expertise.

### Directory Scan Mechanism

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

**Precedence:** Project-level skills override global skills with the same name.

### SKILL.md Structure

**Required frontmatter:**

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

**Metadata vs. Instructions:**

| Component | When Loaded | Token Cost | Purpose |
|-----------|-------------|------------|---------|
| `name` + `description` | Startup (always) | ~100 tokens/skill | Intent matching |
| Body content | On activation | <5k tokens | Execution guidance |
| Bundled files (`docs/`, `scripts/`) | As referenced | Unlimited | Resources |

**Source:** `cline/docs/customization/skills.mdx:18-24`

### Progressive Loading

**Step 1: Register all skills at startup**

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

**Step 2: Inject skill descriptions into system prompt**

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

**Step 3: LLM calls `use_skill` tool when needed**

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

**Step 4: Skill content is loaded and injected**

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

### Skill Bundling: Docs & Scripts

**Problem:** Skills often need supporting files (templates, scripts, docs).

**Solution:** Bundle files in subdirectories, reference from SKILL.md.

**Example structure:**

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

**SKILL.md references:**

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

**Execution:** Cline reads referenced files via `read_file` tool when instructed.

**Source:** `cline/docs/customization/skills.mdx:162-220`

### Skill Toggle & Management

**User controls:**

- Enable/disable skills without deleting
- View all discovered skills in UI
- Create new skills via template

**Rationale:** Avoid context pollution. A deployment skill stays dormant during local dev work.

**Source:** `cline/docs/customization/skills.mdx:85-87`

---

## Continue: Skills as Tools

**Philosophy:** Skills are slash commands (`/`) that users invoke directly or that the LLM calls as tools.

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

**Precedence:** User-defined → Custom → Built-in (first match wins).

### Built-in Slash Commands

Source: `continue/extensions/cli/src/slashCommands.ts`

**Command handler signature:**

```typescript
type CommandHandler = (
  args: string[],
  assistant: AssistantConfig,
  remoteUrl?: string,
  options?: { isRemoteMode?: boolean },
) => Promise<SlashCommandResult> | SlashCommandResult;
```

**Example command implementations:**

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

**Common commands:**
- `/help` - Show keyboard shortcuts and commands
- `/login` - Authenticate with remote service
- `/logout` - Sign out
- `/whoami` - Show current user
- `/info` - Display project/session info
- `/diff` - Show changes
- `/exit` - Quit application

Source: `continue/extensions/cli/src/slashCommands.ts:18-100`

### Custom Slash Commands (User-Defined)

**Config schema:**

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

**Interpolation variables:**
- `{{{ input }}}` - User's selected code or message
- `{{{ language }}}` - Current file's language
- `{{{ filepath }}}` - Current file path
- `{{{ codebase }}}` - Entire codebase context

**Advanced: Custom command with run function**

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

### Slash Command Routing

**CLI entry point:**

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

**Usage in chat loop:**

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

### Skills as LLM Tools (vs. User Commands)

**Dual-mode commands:**

Some slash commands are exposed to the LLM as tools, not just user commands:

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

**When to use:**
- **User slash commands**: User types `/test` to trigger action
- **LLM tools**: LLM autonomously calls `run_terminal_command("npm test")`

**Security:** See [agentic-review-evidence-agent.md](./agentic-review-evidence-agent.md#terminal-command-security-continue) for command security evaluation.

---

## Aider: Command Routing

**Philosophy:** Commands are methods discovered via introspection. Simple prefix matching with ambiguity detection.

### Convention-Based Registration

**Pattern:** Any method prefixed with `cmd_` becomes a slash command.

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

**Example command definitions:**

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

**Docstring as description:** The first line of the docstring becomes the command's help text.

**Name mapping:** `cmd_read_only` → `/read-only`

### Command Dispatch Flow

**1. User input preprocessing**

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

**2. Command detection**

Source: `aider/aider/commands.py:267-268`

```python
def is_command(self, inp):
    return inp[0] in "/!"  # Slash commands or ! for shell
```

**3. Main dispatch logic**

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

**4. Prefix matching with ambiguity detection**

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

**5. Command execution with error handling**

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

### Routing Rules & Precedence

**1. Prefix matching allows abbreviations**

```python
# All valid for /add:
/add file.py
/ad file.py   # Unambiguous prefix

# Invalid (ambiguous):
/a file.py    # Could be /add, /ask, /architect
```

**Result:** Error message listing all matching commands.

**2. Exact match wins over prefix match**

If you have `/test` and `/test-all`:
- `/test` → executes `/test` (exact match)
- `/test-` → executes `/test-all` (only match)
- `/tes` → ambiguous error

**3. Shell command special case**

```python
!ls -la           # Runs shell command via cmd_run
!/bin/bash -c ... # Runs shell command
```

Handled before normal command dispatch.

**4. Mode switching via exceptions**

Some commands don't just execute, they switch the coder mode:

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

The exception propagates up to the main loop, which reinitializes the coder.

### Command Table (Samples)

Based on the introspection pattern, here are common Aider commands:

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

### Autocompletion

**Tab completion for commands and arguments:**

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

**Custom completers per command:**

```python
def completions_add(self):
    """Return list of files for /add command"""
    return list(self.coder.get_all_relative_files())

def completions_drop(self):
    """Return list of currently added files"""
    return list(self.coder.abs_fnames)
```

---

## PR-Agent: Config-Driven Behavior

**Philosophy:** Skills are not commands, but automatic behaviors triggered by webhook events and configured via TOML files.

### Event-Based Command Dispatch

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

### Webhook Event Routing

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

**Event → Command mapping:**

| Event | Action | Commands Config Key | Typical Commands |
|-------|--------|---------------------|------------------|
| `pull_request` | `opened` | `github_app.pr_commands` | `/describe`, `/review` |
| `pull_request` | `synchronize` | `github_app.push_commands` | `/review` (incremental) |
| `issue_comment` | `created` | (parse comment body) | `/ask`, `/improve`, `/update-changelog` |
| `pull_request` | `closed` | (none) | (analytics only) |

### Configuration Hierarchy

**Auto-command configuration:**

```toml
# configuration.toml (global defaults)
[github_app]
pr_commands = ["/describe", "/review --pr_reviewer.num_code_suggestions=0"]
push_commands = ["/review"]
handle_pr_actions = ["opened", "reopened", "ready_for_review"]
handle_push_trigger = true
push_trigger_ignore_merge_commits = true
```

**Per-repo override:**

```toml
# in repo: pyproject.toml
[tool.pr_agent.github_app]
pr_commands = ["/describe", "/generate-labels"]  # Custom for this repo
push_commands = []  # Disable auto-review on push
```

**See also:** [agentic-review-evidence-agent.md](./agentic-review-evidence-agent.md#pr-agent-prompt--config-architecture) for full config loading details.

### Command Parsing from Comments

When a user comments `/ask how does this work?`, PR-Agent parses the command:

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

**Available commands:**
- `/review` - Full PR review
- `/describe` - Generate PR description
- `/improve` - Suggest code improvements
- `/ask <question>` - Ask question about PR
- `/update-changelog` - Update CHANGELOG.md
- `/generate-labels` - Suggest PR labels
- `/similar-issue` - Find similar issues

**Command routing:** PR-Agent has a `PRAgent.handle_request()` method that parses the command string and dispatches to the appropriate tool (e.g., `PRReviewer`, `PRDescription`, `PRCodeSuggestions`).

### Filter Logic Before Routing

Before executing commands, PR-Agent applies filters:

**1. Eligibility check (authentication/licensing)**

```python
if get_identity_provider().verify_eligibility("github", sender_id, api_url) is not Eligibility.NOT_ELIGIBLE:
    await agent.handle_request(...)
else:
    get_logger().info(f"User {sender=} is not eligible")
```

**2. Bot filtering**

```python
if get_settings().get("GITHUB_APP.IGNORE_BOT_PR", False) and sender_type == "Bot":
    get_logger().info(f"Ignoring PR from bot '{sender=}'")
    return
```

**3. Title/label/branch filtering**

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

**Config example:**

```toml
[config]
ignore_repositories = ["org/deprecated-.*"]
ignore_pr_title = ["^\\[WIP\\]", "^\\[Draft\\]"]
ignore_pr_labels = ["skip-review", "auto-generated"]
ignore_pr_source_branches = ["renovate/.*", "dependabot/.*"]
ignore_pr_target_branches = ["production"]
```

### Skill = Tool Class

In PR-Agent, "skills" are tool classes like:

- `PRReviewer` - Code review
- `PRDescription` - PR description generation
- `PRCodeSuggestions` - Improvement suggestions
- `AskPRQuestion` - Q&A about PR
- `UpdateChangelog` - Changelog updates

Each tool has:
- `run()` method - Main execution
- Prompt templates (Jinja2) in `pr_agent/settings/`
- Config section in TOML

**Example routing:**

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

## Routing Patterns

### Pattern 1: Path-Based Routing

**When:** Different skills handle different file types or directories.

**Cline implementation (hypothetical):**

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

**Use case:** Auto-activate Terraform skill when user edits `.tf` files.

### Pattern 2: Language-Based Routing

**When:** Skills are language-specific.

**Continue implementation (hypothetical):**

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

**Use case:** `/test` command adapts to current file's language.

### Pattern 3: Risk-Based Routing (Command Security)

**When:** Commands have different risk profiles and need approval.

**Continue's security evaluation:**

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

**See:** [agentic-review-evidence-agent.md](./agentic-review-evidence-agent.md#terminal-command-security-continue)

### Pattern 4: Mode-Based Routing (Aider)

**When:** Same input should be handled differently based on agent mode.

**Aider's mode switching:**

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

**User can switch modes:**
- `/code` - Switch to code editing mode
- `/ask` - Switch to Q&A mode
- `/architect` - Switch to architecture mode

**Routing:** Same input "how should we handle errors?" gets different treatment:
- **Code mode:** Generate try-except blocks
- **Ask mode:** Explain error handling patterns
- **Architect mode:** Design error handling architecture

### Pattern 5: Priority-Based Routing (Cline)

**When:** Multiple skills match, choose by priority.

**Hypothetical skill priority:**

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

**Example:**
- `pr-review-security` (priority: 90) - Security-focused review
- `pr-review-general` (priority: 50) - General code review

Query: "check for SQL injection" → selects `pr-review-security`

### Pattern 6: Fallback Chain

**When:** Primary skill fails, try alternatives.

**PR-Agent's model fallback (adapted to skills):**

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

## Skill Composition & Conflict Resolution

### Problem: Multiple Skills Match

**Scenario:** User asks "review this code for issues"

Matching skills:
1. `code-review-security` - Security vulnerabilities
2. `code-review-performance` - Performance issues
3. `code-review-style` - Code style violations
4. `code-review-general` - Comprehensive review

**Resolution strategies:**

### Strategy 1: Exact Match Wins (Aider)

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

**Example:**
- Input: `/test`
- Commands: `/test`, `/test-all`, `/test-watch`
- Resolution: `/test` (exact match)

### Strategy 2: Semantic Similarity Ranking (Cline)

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

**Example:**
- Query: "check for SQL injection"
- Top skills by similarity:
  1. `security-review` (0.92)
  2. `code-review-general` (0.75)
  3. `database-best-practices` (0.71)
- Resolution: `security-review` (clear winner)

### Strategy 3: Skill Composition (Orchestrated)

Instead of choosing one skill, combine multiple:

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

**Sweep's multi-pass review uses this pattern** (see [agentic-review-evidence-agent.md](./agentic-review-evidence-agent.md#multi-pass-review-orchestration-sweep)).

### Strategy 4: User Configuration Wins

**PR-Agent approach:** User specifies exact commands in config.

```toml
[github_app]
pr_commands = [
    "/describe --pr_description.add_original_user_description=false",
    "/review --pr_reviewer.require_all_tests_to_pass=true --pr_reviewer.num_code_suggestions=5",
]
```

**No ambiguity:** Explicitly configured commands always execute in order.

### Strategy 5: Context-Based Filtering

**Filter skills by active context before matching:**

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

**Example:**
- Context: Editing `Dockerfile`
- All skills: 50
- After filtering: `docker-build`, `docker-compose-orchestration`, `docker-security`
- After matching query "how to optimize build": `docker-build`

### Conflict Example: Overlapping Commands

**Problem:** Two extensions both define `/test`

**Aider's solution (implicit):** Only one `Commands` instance, so no conflict possible.

**Continue's solution:** Precedence order:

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

**User override example:**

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

This **overrides** the built-in `/test` command.

### Skill Dependencies

**Problem:** Some skills require other skills to run first.

**Solution: Dependency graph:**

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

**Example:**
- `deploy-to-prod` depends on `run-tests` and `build-docker-image`
- User invokes `/deploy-to-prod`
- Agent automatically runs `/run-tests` and `/build-docker-image` first

---

## Recommendations for AI Review Service

### Phase 1: Define Skill Interface (Week 1)

**Goal:** Establish a unified skill model.

**Recommended schema:**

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

**Example skill implementation:**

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

### Minimal `.ai_review.yml` Proposal (config-first routing)

This is a minimal, service-oriented config schema that matches the extracted pattern:
`Router (select skills) → Skills (produce findings/evidence) → Aggregator (merge + publish)`.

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

Key design notes:
- Prefer deterministic match signals first (paths, labels, language, CODEOWNERS) before fuzzy matching.
- Enforce tool allowlists + timeouts per skill; treat tool outputs as evidence inputs to the aggregator.
- Resolve conflicts by `priority` + evidence strength; if still ambiguous, surface “needs human confirmation”.

### Phase 2: Implement Discovery (Week 2)

**Borrow from Cline's progressive loading:**

**Step 1: Scan for skills at startup**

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

**Step 2: Inject skill metadata into prompts**

```python
def build_system_prompt(registry: SkillRegistry) -> str:
    skills_section = "\n## Available Skills\n\n"
    for skill in registry.skills.values():
        if skill.metadata.enabled:
            skills_section += f"- **{skill.metadata.name}**: {skill.metadata.description}\n"
    
    return BASE_SYSTEM_PROMPT + skills_section
```

### Phase 3: Implement Routing (Week 3)

**Borrow from Aider's disambiguation logic:**

**Step 1: Match skills to query**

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

**Step 2: Disambiguate**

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

**Step 3: Execute**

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

### Phase 4: Add Slash Commands (Week 4)

**Borrow from Continue's slash command system:**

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

**User invokes:**
```
/security
```

**Agent routes to `security-review` skill.**

### Phase 5: Add Composition (Week 5)

**Borrow from Sweep's multi-pass orchestration:**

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

### Recommended Tech Stack

**Skill loading:**
- **importlib** - Dynamic skill module loading
- **pydantic** - Skill metadata validation
- **glob** / **pathlib** - Directory scanning

**Routing:**
- **rapidfuzz** - Fuzzy string matching for skill descriptions
- **sentence-transformers** - Semantic similarity (OPTIONAL, for advanced routing)

**Execution:**
- **asyncio** - Parallel skill execution
- **tenacity** - Retry logic for skill failures

**Storage:**
- **Redis** - Cache skill results (TTL 1 hour)
- **PostgreSQL** - Skill execution history

### Testing Strategy

**Unit tests:**
- Skill metadata parsing
- can_handle() logic for each skill
- Routing disambiguation (test ambiguous queries)

**Integration tests:**
- Full flow: query → skill selection → execution
- Command parsing (`/review` → routes to correct skill)
- Multi-skill composition

**Load tests:**
- 100 concurrent skill executions
- Test skill registry doesn't leak memory
- Verify skill isolation (one failing skill doesn't crash others)

### Example Project Structure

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

### Metrics to Track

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

**Cross-references:**
- [agentic-review-context-building.md](./agentic-review-context-building.md) - Context provider patterns
- [agentic-review-evidence-agent.md](./agentic-review-evidence-agent.md) - Orchestration patterns
