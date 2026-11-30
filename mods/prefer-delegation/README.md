# prefer-delegation

A Claude Code mod that adds a section to the system prompt on Fable and Mythos models.
The section tells the model to delegate sizable tasks to subagents unless other instructions say otherwise.

The mod adds nothing on other models, and nothing on a request that does not offer the `Agent` tool.
`SKILL.md` describes the conditions and the section.

## Install

Install it globally with apm:

```bash
apm install -g ngicks/agents-package/mods/prefer-delegation
```

apm copies `.apm/skills/prefer-delegation/` to `~/.claude/skills/prefer-delegation/`.
Claude Code adopts it as the plugin `prefer-delegation@skills-dir` in the next session.
A session that is already running keeps the system prompt it started with.

For a one-off session from a checkout:

```bash
claude --plugin-dir ./mods/prefer-delegation/.apm/skills/prefer-delegation
```

## Develop

```bash
claude plugin validate mods/prefer-delegation/.apm/skills/prefer-delegation
claude plugin test mods/prefer-delegation/.apm/skills/prefer-delegation
```

Claude Code writes the API types to `.claude-plugin/types/` whenever it loads the mod from `.apm/skills/prefer-delegation/`.
After that, `tsc -p mods/prefer-delegation/.apm/skills/prefer-delegation` type-checks it.

## Layout notes

- `hooks/hooks.json` carries a `description` key.
  - apm merges any `hooks/*.json` whose values are all lists into `settings.json` as settings hooks.
  - A string value stops that merge, so `modules` stays out of the user's settings.
- `.claude-plugin/plugin.json` has no `$schema`.
  - apm 0.29.0 refuses a manifest whose `$schema` is Claude Code's plugin schema.
- The mod lives under `.apm/skills/prefer-delegation/`, and `apm.yml` at this folder's root makes it an apm package (`package_type: apm_package`).
  - apm deploys a skill directory whole into `~/.claude/skills/`, which is where Claude Code adopts skill plugins.
  - `.claude-plugin/plugin.json` sits inside the skill directory, so apm copies it as a plain file and does not read it.
  - A manifest at this folder's root would make apm install the mod as a native Claude plugin. apm 0.39.0 vets that manifest and parks a plugin with a field it does not know, such as `types`.
