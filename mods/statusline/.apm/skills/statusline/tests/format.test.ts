import { describe, expect, test } from 'claude-code/testing'
import {
  HINT_CHROME_WIDTH,
  cellWidth,
  contextLabel,
  formatStatusLine,
  formatStatusRow,
  formatUsage,
  modelDisplayName,
  rateLimitPercent,
  truncateStart,
  worktreeNameOf,
} from '../hooks/format'

const parts = {
  model: 'Opus 5.5 (1M context)',
  effort: 'medium',
  percent: 7,
  cwd: '/home/u/src/agents-package/main',
  worktree: 'main',
}

describe('modelDisplayName', () => {
  test('names a model id the way /model does', () => {
    expect(modelDisplayName('claude-opus-5-5[1m]')).toBe('Opus 5.5 (1M context)')
    expect(modelDisplayName('claude-haiku-4-5-20251001')).toBe('Haiku 4.5')
    expect(modelDisplayName('claude-fable-5-1')).toBe('Fable 5.1')
    expect(modelDisplayName('us.anthropic.claude-sonnet-5-5-v1:0')).toBe('Sonnet 5.5')
  })

  test('keeps an id it does not recognize', () => {
    expect(modelDisplayName('gpt-oss-120b')).toBe('gpt-oss-120b')
  })
})

describe('worktreeNameOf', () => {
  test('names a linked worktree by its git dir', () => {
    expect(worktreeNameOf('/src/repo/.bare/worktrees/main')).toBe('main')
    expect(worktreeNameOf('/src/repo/.git/worktrees/feature-x/')).toBe('feature-x')
  })

  test('has no name for a main working tree', () => {
    expect(worktreeNameOf('/src/repo/.git')).toBeUndefined()
  })
})

describe('truncateStart', () => {
  test('keeps the end of the text behind an ellipsis', () => {
    expect(truncateStart('/a/b/c/d', 5)).toBe('…/c/d')
    expect(truncateStart('/a/b', 4)).toBe('/a/b')
    expect(truncateStart('/a/b', 0)).toBe('')
  })
})

describe('cellWidth', () => {
  test('counts the emoji labels as two cells and ⛕ as one', () => {
    expect(cellWidth('🤖🔋🪫📂')).toBe(8)
    expect(cellWidth('⛕ main')).toBe(6)
  })
})

describe('contextLabel', () => {
  test('shows a full battery below 60% and a low battery from 60%', () => {
    expect(contextLabel(0)).toBe('🔋')
    expect(contextLabel(59)).toBe('🔋')
    expect(contextLabel(60)).toBe('🪫')
    expect(contextLabel(100)).toBe('🪫')
  })
})

describe('formatStatusLine', () => {
  test('labels every component', () => {
    expect(formatStatusLine(parts)).toBe(
      '🤖 Opus 5.5 (1M context) @ medium | 🔋 s: 7 % | 📂 /home/u/src/agents-package/main | ⛕ main',
    )
  })

  test('labels a context used from 60% with a low battery', () => {
    expect(formatStatusLine({ ...parts, percent: 60 })).toBe(
      '🤖 Opus 5.5 (1M context) @ medium | 🪫 s: 60 % | 📂 /home/u/src/agents-package/main | ⛕ main',
    )
  })

  test('adds the 5-hour and 7-day rate limits after the session figure', () => {
    expect(formatStatusLine({ ...parts, percent: 23, fiveHour: 5, sevenDay: 27 })).toBe(
      '🤖 Opus 5.5 (1M context) @ medium | 🔋 s: 23, 5h: 5, w: 27 % | 📂 /home/u/src/agents-package/main | ⛕ main',
    )
  })

  test('leaves out a rate limit window that has no reading', () => {
    expect(formatUsage({ percent: 23, sevenDay: 27 })).toBe('s: 23, w: 27 %')
    expect(formatUsage({ fiveHour: 0 })).toBe('s: 0, 5h: 0 %')
  })

  test('reads a rate limit window by kind as a whole percentage', () => {
    const limits = [
      { kind: 'five_hour', percentUsed: 4.6 },
      { kind: 'seven_day', percentUsed: 27 },
    ]
    expect(rateLimitPercent(limits, 'five_hour')).toBe(5)
    expect(rateLimitPercent(limits, 'seven_day')).toBe(27)
    expect(rateLimitPercent(limits, 'spend_limit')).toBeUndefined()
    expect(rateLimitPercent(undefined, 'five_hour')).toBeUndefined()
  })

  test('leaves out effort and worktree when absent', () => {
    expect(formatStatusLine({ model: 'Haiku 4.5', cwd: '/x' })).toBe('🤖 Haiku 4.5 | 🔋 s: 0 % | 📂 /x')
  })

  test('cuts the start of cwd so the line fills the width exactly', () => {
    const full = cellWidth(formatStatusLine(parts))
    const line = formatStatusLine(parts, full - 10)
    expect(cellWidth(line)).toBe(full - 10)
    expect(line).toBe('🤖 Opus 5.5 (1M context) @ medium | 🔋 s: 7 % | 📂 …/agents-package/main | ⛕ main')
  })

  test('drops cwd when nothing of it fits', () => {
    expect(formatStatusLine(parts, 10)).toBe('🤖 Opus 5.5 (1M context) @ medium | 🔋 s: 7 % | ⛕ main')
  })
})

describe('formatStatusRow', () => {
  const status = formatStatusLine(parts)
  const width = cellWidth(status)

  test('leaves room for the hint line chrome', () => {
    expect(formatStatusRow(parts, width + HINT_CHROME_WIDTH)).toBe(status)
    expect(formatStatusRow(parts, width + HINT_CHROME_WIDTH - 1)).toBe(formatStatusLine(parts, width - 1))
  })

  test('keeps the whole status while the width is unknown', () => {
    expect(formatStatusRow(parts, undefined)).toBe(status)
  })
})
