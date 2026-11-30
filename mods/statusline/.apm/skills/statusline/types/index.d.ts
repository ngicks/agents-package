export type StatusParts = {
  model: string
  effort?: string
  percent?: number
  fiveHour?: number
  sevenDay?: number
  cwd: string
  worktree?: string
}

declare module 'claude-code' {
  interface PluginState {
    statusline: { parts: StatusParts | null }
  }
}
