## ADDED Requirements

### Requirement: Produce key implementation notes under docs/
The system SHALL produce key implementation notes under `docs/` that can directly guide building an AI review service with agentic evidence collection and skill-based rules.

#### Scenario: Notes are generated
- **WHEN** the research task completes
- **THEN** the repository contains one or more documents under `docs/` covering:
  - evidence pack design and context selection
  - evidence agent tool execution and safety controls
  - skill/rule routing and aggregation

### Requirement: Notes are grounded in source code locations
The notes MUST cite concrete source code locations (repository + path) for where each key mechanism is implemented.

#### Scenario: A reader validates a claim
- **WHEN** a claim is made in the notes (e.g., how context is selected)
- **THEN** the notes include at least one code location reference that can be opened locally in the pulled repository

### Requirement: Notes include a recommended architecture for AI review service
The notes SHALL propose a minimal architecture that separates evidence collection (tool-using agent) from review writing (schema-constrained output) and includes observability.

#### Scenario: Reader uses the notes to implement
- **WHEN** the reader starts implementing a review service
- **THEN** the notes provide a concrete pipeline and suggested configuration shape (e.g., `.ai_review.yml` routing)
