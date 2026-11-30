# statusline

A Claude Code mod that draws a status on a line of its own below the hint line under the prompt:

```
  ⏵⏵ auto mode on (shift+tab to cycle)
  🤖 Opus 5.5 (1M context) @ medium | 🔋 s: 23, 5h: 5, w: 27 % | 📂 /home/u/src/agents-package/main | ⛕ main
```

The cwd is cut from the left so the whole line fits the terminal width.
`SKILL.md` describes each component.

## Install

Install it globally with apm:

```bash
apm install -g ngicks/agents-package/mods/statusline
```

apm copies `.apm/skills/statusline/` to `~/.claude/skills/statusline/`.
Claude Code adopts it as the plugin `statusline@skills-dir` in the next session.
Run `/reload-plugins` to load it into a running session.

For a one-off session from a checkout:

```bash
claude --plugin-dir ./mods/statusline/.apm/skills/statusline
```

## Develop

```bash
claude plugin validate mods/statusline/.apm/skills/statusline
claude plugin test mods/statusline/.apm/skills/statusline
```

Claude Code writes the API types to `.claude-plugin/types/` whenever it loads the mod from `.apm/skills/statusline/`.
After that, `tsc -p mods/statusline/.apm/skills/statusline` type-checks it.

## Layout notes

- The folder, the skill and the plugin are all named `statusline`.
  - Claude Code reserves plugin names starting with `claude-`.
- `hooks/hooks.json` carries a `description` key.
  - apm merges any `hooks/*.json` whose values are all lists into `settings.json` as settings hooks.
  - A string value stops that merge, so `modules` stays out of the user's settings.
- `.claude-plugin/plugin.json` has no `$schema`.
  - apm 0.29.0 refuses a manifest whose `$schema` is Claude Code's plugin schema.
- The mod lives under `.apm/skills/statusline/`, and `apm.yml` at this folder's root makes it an apm package (`package_type: apm_package`).
  - apm deploys a skill directory whole into `~/.claude/skills/`, which is where Claude Code adopts skill plugins.
  - `.claude-plugin/plugin.json` sits inside the skill directory, so apm copies it as a plain file and does not read it.
  - A manifest at this folder's root would make apm install the mod as a native Claude plugin. apm 0.39.0 vets that manifest and parks a plugin with a field it does not know, such as `types`.
