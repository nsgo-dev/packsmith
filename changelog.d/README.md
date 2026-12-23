# Changelog fragments

Each pull request with a user-visible change adds a kebab-case file here, such as `keep-pinned-version.md`:

```markdown
### Fixed

- Keep an addon on its chosen version after a repair. (#12 by @alice)
```

- Use only the headings `Added`, `Changed`, `Deprecated`, `Removed`, `Fixed` and `Security`.
- Write one sentence of at most 120 characters per bullet, starting with a verb.
- State what changes for the player, without causes or internals.
- End with the issue or pull request and its author. Extend an existing fragment when the work belongs to the same feature.
- Leave out refactors, tests, tooling and documentation.

A release moves the fragments into `CHANGELOG.md` and deletes them. Keep this file.
