# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.0.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [1.1.0] - YYYY-MM-DD

### Added
- **Orchestration**:
  - Added a new `kestra` toolset to interact with the Kestra orchestration platform. This allows AI agents to list, trigger, and manage Kestra flows.
  - The Python client has been updated with a dedicated "Kestra" tab and workflow.
- **Documentation**:
  - Added a use case for orchestrating complex security tasks using Kestra.

## [1.0.0] - 2024-05-21

### Added
- **Core Server**: Forked from `github/github-mcp-server` and repurposed as a security-focused, local system introspection tool.
- **Security & Compliance**:
  - Implemented Role-Based Access Control (RBAC) with a `rbac.json` configuration file.
  - Created an immutable, chain-hashed audit log (`audit.log`) for NIS2/ISO compliance.
  - Added native sandboxing for Linux (AppArmor profile), OpenBSD (`pledge`/`unveil`), and FreeBSD (Jails setup script).
- **Client GUI**:
  - Developed a full-featured Python client using PyQt6.
  - Modular UI with dedicated tabs for Processes, Services, Docker, Audit Logs, and AI Chat.
  - Internationalization support (fr/en).
- **Toolsets**:
  - `system`: List processes.
  - `services`: List systemd services.
  - `security`: Check system integrity with AIDE.
  - `filesystem`: Read log file tails.
  - `docker`: List, start, stop, and restart containers.
  - `audit`: Verify the integrity of the audit log.
  - `llm`: Analyze text and provide context-aware chat (designed for local LLMs).
- **Build & Deployment**:
  - `build.sh` script to automate server compilation and Python environment setup.

### Changed
- **Specialization**: Removed all GitHub-specific code, toolsets, and dependencies.
- **Authentication**: Switched from a single token to a multi-token, role-based system (`MASAQ_TOKENS`).
- **Documentation**: Completely rewrote `README.md` to reflect the project's new mission and provide detailed setup instructions for all features.

### Fixed
- Correctly integrated RBAC checks and role-based audit logging for every tool call.