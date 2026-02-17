## ADDED Requirements

### Requirement: Third-party source code is pulled into a dedicated path
The system SHALL pull selected open-source repositories into a dedicated workspace path for long-term reading, without deleting or overwriting existing clones by default.

#### Scenario: Initial pull into a clean workspace
- **WHEN** the pull step runs and the target directory does not exist
- **THEN** a dedicated directory (e.g. `third_party/agentic-review-sources/`) is created
- **THEN** each configured repository is cloned into its own subdirectory

#### Scenario: Re-running pull after repositories already exist
- **WHEN** the pull step runs and a repository directory already exists
- **THEN** the workflow SHALL NOT delete the existing directory
- **THEN** the workflow SHALL either (a) skip the repo or (b) fetch updates in-place, based on an explicit option

### Requirement: Repository list and pinned versions are recorded
The system SHALL record, for each pulled repository, the remote URL and a pinned revision (commit SHA or tag) to make later reading and notes reproducible.

#### Scenario: After pulling repositories
- **WHEN** the pull step completes
- **THEN** a lock/manifest document is written or updated under `docs/` that lists repo URL + pinned revision + local path

### Requirement: Pull operations are safe and resource-bounded
The system SHOULD prefer shallow clones (`--depth 1`) for speed, but MUST allow switching to full history if deeper blame/history is needed.

#### Scenario: Default pull
- **WHEN** no special options are provided
- **THEN** repositories are cloned with shallow history

#### Scenario: Deep history requested
- **WHEN** deep history mode is requested
- **THEN** repositories are cloned or converted to full history without deleting existing clones
