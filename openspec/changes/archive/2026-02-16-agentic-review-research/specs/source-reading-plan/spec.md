## ADDED Requirements

### Requirement: Reading plan states objectives and expected outputs
The system SHALL define a reading plan whose purpose is to learn advanced open-source designs and implementations for: context building, evidence-driven agent workflows, and skill-based routing.

#### Scenario: A reader starts the plan
- **WHEN** the reader opens the reading plan document
- **THEN** the plan lists the learning objectives and the concrete output documents to produce under `docs/`

### Requirement: Reading plan identifies entry points per project
For each selected open-source project, the plan SHALL identify code entry points and the specific modules to inspect for:
- context selection and token budgeting
- tool execution (bash/commands) and safety constraints
- memory/state/skill implementations and routing

#### Scenario: Reader follows a project section
- **WHEN** the reader follows the project section
- **THEN** they can navigate to the named modules/files and understand what questions to answer

### Requirement: Reading plan defines a consistent checklist
The plan SHALL include a repeated checklist template that is applied to each project to avoid ad-hoc notes.

#### Scenario: Using the checklist
- **WHEN** the reader completes a project review
- **THEN** the notes include: design goal, context strategy, tool model, skill/rules mechanism, observability, and pitfalls
