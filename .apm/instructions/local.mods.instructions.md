---
description: "Layout rules for the Claude Code mods under mods/"
applyTo: ""
---

### mods layout

Each directory under `mods/` is one Claude Code mod shipped as a skill plugin inside an apm package.
Consumers install it with `apm install -g ngicks/agents-package/mods/<name>`,
and apm copies `mods/<name>/.apm/skills/<name>/` whole into `~/.claude/skills/<name>/`.
Claude Code adopts every folder there that holds `.claude-plugin/plugin.json` as `<plugin>@skills-dir`.

- Files at `mods/<name>/`:
  - `apm.yml`: the apm package metadata. `name`, `version` and `description` match `plugin.json`.
  - `README.md`.
- Files of the mod, all under `mods/<name>/.apm/skills/<name>/`:
  - `SKILL.md`: the skill the plugin carries.
  - `.claude-plugin/plugin.json`: `name`, `version`, `description`, `author`, `"skills": ["./"]`.
  - `hooks/hooks.json`: `{ "description": "...", "modules": ["./register.ts"] }`.
  - `hooks/register.ts` (or `.tsx` when it uses JSX): the hooks module.
  - `tests/*.test.ts`: run with `claude plugin test mods/<name>/.apm/skills/<name>`.

### Keep the plugin manifest inside the skill directory

- Never put `.claude-plugin/` at `mods/<name>/`.
  - A manifest at the package root makes apm install the mod as a native Claude plugin.
  - apm 0.39.0 vets that manifest and parks a plugin with a top-level field it does not know, such as `types`.
    The mod is then not deployed for Claude.
- Inside `.apm/skills/<name>/` apm copies the manifest as a plain file and does not read it.
  - Claude Code needs the manifest there to adopt the skills folder as a plugin.
- Do not start the plugin name with `claude-`.
  - Claude Code reserves it; `claude plugin validate` fails.
  - The directory name may still start with `claude-`.

### Keep apm from merging the hooks module into settings

- `hooks/hooks.json` must carry a string key such as `description` beside `modules`.
  - apm merges any `hooks/*.json` whose values are all lists into the user's `settings.json`.
  - A lone `modules` list lands there as a bogus `hooks.modules` entry.

### Verify before shipping

```bash
claude plugin validate mods/<name>/.apm/skills/<name>
claude plugin test mods/<name>/.apm/skills/<name>
```

Then install it globally into a throwaway home and check that Claude Code loads it:

```bash
H=$(mktemp -d) && mkdir -p "$H/.claude"
HOME=$H CLAUDE_CONFIG_DIR=$H/.claude apm install -g -t claude "$PWD/mods/<name>"
CLAUDE_CONFIG_DIR=$H/.claude claude plugin list
```

- The lockfile entry must say `package_type: apm_package`.
- The install output must say `1 skill(s) integrated` and must not say `Parked native plugin`.
- `~/.claude/skills/<name>/.claude-plugin/plugin.json` must exist.
- `settings.json` must not gain any `hooks` entry from the mod.
- `claude plugin list` must show `<plugin>@skills-dir` with `Status: ✔ loaded`.
