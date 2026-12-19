import { describe, it, expect } from 'vitest'
import { completeBuiltin, getLocalizedText } from './builtinCommands'

describe('completeBuiltin', () => {
  it('completes the first word into command names', () => {
    const out = completeBuiltin('gi')
    expect(out.length).toBeGreaterThan(0)
    expect(out[0]).toMatchObject({ token: 'git', full: 'git', kind: 'command' })
    expect(out.every(c => c.token.startsWith('gi'))).toBe(true)
  })

  it('keeps the row of an exactly-typed command, with its description', () => {
    const out = completeBuiltin('tar')
    expect(out).toHaveLength(1)
    expect(out[0]).toMatchObject({ token: 'tar', full: 'tar', kind: 'command' })
    expect(out[0].desc).toBeDefined()
  })

  it('suggests subcommands of the root command', () => {
    const out = completeBuiltin('git sta')
    const tokens = out.map(c => c.token)
    expect(tokens).toContain('status')
    expect(tokens).toContain('stash')
    expect(out[0].full).toBe('git status')
    // The typed part is what is highlighted; the rest is the insertion.
    expect(out[0].matchLength).toBe(3)
  })

  it('suggests all subcommands when the line ends with a space', () => {
    const out = completeBuiltin('git ')
    expect(out.map(c => c.token)).toContain('commit')
    expect(out[0].full).toBe('git init')
    expect(out[0].matchLength).toBe(0)
  })

  it('descends into nested subcommands', () => {
    const out = completeBuiltin('docker compose u')
    expect(out.map(c => c.token)).toContain('up')
    expect(out[0].full).toBe('docker compose up')
  })

  it('suggests long options for a word starting with "-"', () => {
    const out = completeBuiltin('git log --on')
    expect(out.length).toBe(1)
    expect(out[0]).toMatchObject({ token: '--oneline', full: 'git log --oneline', kind: 'flag' })
  })

  it('suggests short options for a lone "-"', () => {
    const out = completeBuiltin('grep -')
    const tokens = out.map(c => c.token)
    expect(tokens).toContain('-i')
    expect(tokens).toContain('--ignore-case')
  })

  it('skips the token after a value-consuming option', () => {
    // -m eats "msg", so the next word is a positional argument: nothing.
    const out = completeBuiltin('git commit -m msg')
    expect(out).toEqual([])
    // ...but the option list is back after it.
    expect(completeBuiltin('git commit -m msg --am').map(c => c.token)).toContain('--amend')
  })

  it('gives nothing once a positional argument is on the line', () => {
    expect(completeBuiltin('git push origin')).toEqual([])
    expect(completeBuiltin('git status somefile')).toEqual([])
  })

  it('gives nothing for unknown commands or lines', () => {
    expect(completeBuiltin('')).toEqual([])
    expect(completeBuiltin('definitelynotacommand su')).toEqual([])
    expect(completeBuiltin('definitelynotacommand')).toEqual([])
  })

  it('caps the candidate list', () => {
    expect(completeBuiltin('git ').length).toBeLessThanOrEqual(25)
    expect(completeBuiltin('git ', 3).length).toBeLessThanOrEqual(3)
  })

  it('offers more than five subcommands for large command trees', () => {
    // Issue #1943: the popup used to stop at five rows, hiding most of
    // helm's subcommands.
    const out = completeBuiltin('helm ')
    expect(out.length).toBeGreaterThan(5)
    expect(out.map(c => c.token)).toContain('lint')
    expect(out.map(c => c.token)).toContain('create')
  })

  it('does not repeat a non-repeatable option already on the line', () => {
    const out = completeBuiltin('grep -i -')
    expect(out.map(c => c.token)).not.toContain('--ignore-case')
  })

  it('skips flags after "--" ends option parsing', () => {
    expect(completeBuiltin('git checkout -- st')).toEqual([])
  })

  it('lists options after the command name too, not only subcommands', () => {
    const out = completeBuiltin('tar ')
    expect(out.map(c => c.token)).toContain('--create')
    expect(out.map(c => c.token)).toContain('--file')
    // A command with subcommands still leads with them.
    const gitOut = completeBuiltin('git ')
    expect(gitOut[0].kind).toBe('subcommand')
  })

  it('suggests declared positional arguments (kubectl get <resource>)', () => {
    const out = completeBuiltin('kubectl get no')
    expect(out.map(c => c.token)).toContain('nodes')
    expect(out[0].full).toBe('kubectl get nodes')
    // Aliases and prefix filtering work too.
    expect(completeBuiltin('kubectl get po').map(c => c.token)).toContain('pods')
    // After the first argument is committed, the argument slot is spent but
    // options remain reachable, both after a space and after a dash.
    const afterArg = completeBuiltin('kubectl get pods ')
    expect(afterArg.map(c => c.token)).not.toContain('nodes')
    expect(afterArg.map(c => c.token)).toContain('--output')
    expect(completeBuiltin('kubectl get pods -').map(c => c.token)).toContain('--watch')
  })

  it('completes the command after a pipe', () => {
    const out = completeBuiltin('ps aux | ')
    expect(out.map(c => c.token)).toContain('grep')
    expect(out.map(c => c.token)).toContain('sort')
    // Consumers lead the list over alphabetical order.
    expect(out[0].token).toBe('grep')
    const filtered = completeBuiltin('ps aux | sor')
    expect(filtered).toHaveLength(1)
    expect(filtered[0]).toMatchObject({ token: 'sort', full: 'ps aux | sort', kind: 'command' })
    // Chained segments keep completing options.
    expect(completeBuiltin('ps aux | grep --ign').map(c => c.token)).toContain('--ignore-case')
    // Other operators start a fresh segment too.
    expect(completeBuiltin('make && ').map(c => c.token)).toContain('grep')
    expect(completeBuiltin('cd /tmp; ').map(c => c.token)).toContain('grep')
  })
})

describe('getLocalizedText', () => {
  it('picks zh_cn for zh-CN and en for every other locale', () => {
    const text = { en: 'List files', zh_cn: '列出文件' }
    expect(getLocalizedText(text, 'zh-CN')).toBe('列出文件')
    expect(getLocalizedText(text, 'zh-TW')).toBe('List files')
    expect(getLocalizedText(text, 'en')).toBe('List files')
    expect(getLocalizedText(text, 'ja')).toBe('List files')
    expect(getLocalizedText(undefined, 'en')).toBeUndefined()
  })
})
