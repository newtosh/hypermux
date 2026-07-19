# HyperMux Project Conventions

## Documentation Locations

### Worklog

**Location**: `~/obsidian/dev-spec/hypermux-worklog`

The project worklog is maintained in Obsidian for better cross-project organization and linking capabilities. This allows:

- Integration with personal knowledge management system
- Cross-referencing with other development notes
- Better version history tracking outside of git
- Rich markdown features and linking

**Usage**:

- Document daily development activities
- Track feature implementations
- Record technical decisions and rationale
- Maintain implementation history

### Repository Documentation

**Standard GitHub Documentation** (stored IN repository):

- `README.md` - Project overview, setup, usage
- `CONTRIBUTING.md` - Contribution guidelines
- `SECURITY.md` - Security policy and vulnerability reporting
- `LICENSE` - Project license
- `CODE_OF_CONDUCT.md` - Community guidelines

**Rationale**: These files are GitHub-validated and provide important context for:

- Repository visitors
- Potential contributors
- GitHub's security and community features
- Open source compliance

**Non-Standard Documentation** (stored in `~/obsidian/dev-spec/hypermux-worklog`):

- Daily worklogs and development journals
- Detailed technical implementation notes
- Design decision records (beyond what's in git commits)
- Personal development notes and TODO lists
- Research and exploration notes
- Architecture brainstorming

### Quick Reference

```
Repository (git tracked):
├── README.md              ✅ Keep in repo
├── CONTRIBUTING.md        ✅ Keep in repo
├── SECURITY.md            ✅ Keep in repo
├── LICENSE                ✅ Keep in repo
└── CODE_OF_CONDUCT.md     ✅ Keep in repo

External (Obsidian):
└── ~/obsidian/dev-spec/hypermux-worklog/
    ├── 2025-12-18-modal-improvements.md
    ├── technical-decisions.md
    ├── architecture-notes.md
    └── daily-logs/
```

---

## File Organization Rules

### What Goes in Repository

1. **Code and Tests**: All source code, test files, build configurations
2. **GitHub-Standard Docs**: README, CONTRIBUTING, SECURITY, LICENSE
3. **API Documentation**: Generated from code comments
4. **User-Facing Guides**: Installation, configuration, usage guides
5. **Project Metadata**: package.json, go.mod, .gitignore, etc.

### What Goes in Obsidian Worklog

1. **Development Journals**: Daily work logs, implementation details
2. **Decision Records**: Why certain approaches were chosen
3. **Research Notes**: Technology evaluation, proof of concepts
4. **Personal TODOs**: Task lists, priorities, reminders
5. **Learning Notes**: New techniques, gotchas, lessons learned
6. **Meeting Notes**: Design discussions, stakeholder feedback

---

## Workflow

### Starting a Feature

1. Create entry in Obsidian worklog: `~/obsidian/dev-spec/hypermux-worklog/`
2. Document goals, approach, technical decisions
3. Work on implementation
4. Update worklog with progress and learnings

### Completing a Feature

1. Finalize worklog entry with outcomes and key decisions
2. Update repository README if user-facing changes
3. Update CONTRIBUTING.md if development process changes
4. Create git commit with reference to worklog if needed

### Documentation Updates

1. **User-facing changes** → Update README.md in repo
2. **Security concerns** → Update SECURITY.md in repo
3. **Process changes** → Update CONTRIBUTING.md in repo
4. **Technical details** → Update Obsidian worklog
5. **Implementation notes** → Update Obsidian worklog

---

## Integration with Development Tools

### Claude Code

When creating worklogs or technical documentation:

- Generate initial content in project directory for review
- Move finalized worklogs to `~/obsidian/dev-spec/hypermux-worklog/`
- Keep repository documentation (README, etc.) in git

### Git Commits

- Reference worklog entries when helpful: "See worklog: modal-improvements.md"
- Keep commit messages concise but descriptive
- Detailed rationale lives in worklog, not commit messages

### Obsidian

- Use wiki-links for cross-referencing: `[[2025-12-18-modal-improvements]]`
- Tag entries: `#hypermux #ui #modal #bugfix`
- Create daily notes for ongoing work
- Link to git commits when applicable

---

*Last Updated: 2025-12-18*
