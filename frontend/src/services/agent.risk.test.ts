// Regression tests for FE-P0-2: getRisk must default to 'dangerous' for
// missing / wrong-typed / unknown risk values rather than 'write', so a
// model that omits or typos the field cannot bypass the user's
// read-only / confirm_write confirmation mode.
//
// getRisk is async since the local risk classification moved to the Go
// backend (ClassifyCommandRisk binding — the same classifier the MCP exec
// gate uses). The classifier's pattern correctness is proven in
// backend/ai/mcp/risk_mirror_test.go; these tests verify the frontend
// combination contract (default-closed + max(modelRisk, localRisk)) against
// a mock that returns the documented verdict for each command.

import { describe, expect, it, vi } from 'vitest'

// agent.ts transitively pulls in terminalAgent.ts → terminalManager.ts → xterm
// addons that expect a browser `self` global. Stub the wails runtime + the
// terminal manager so the module graph is small enough to load in vitest.
vi.mock('@wailsio/runtime', () => ({
  Events: { On: vi.fn(() => () => {}), Off: vi.fn() },
}))

// settings.ts 顶层常量 DEFAULT_UI_FONT_SIZE 引用 navigator；node 测试环境
// 无 navigator。vi.hoisted 保证在模块加载前就设置好全局。
vi.hoisted(() => {
  Object.defineProperty(globalThis, 'navigator', {
    value: { userAgent: 'node' },
    configurable: true,
  })
})

// Classifier verdicts for the commands used below — mirrors what the Go
// classifier returns (asserted for real in backend/ai/mcp/risk_mirror_test.go).
const GO_VERDICTS: Record<string, 'read' | 'write' | 'dangerous'> = {
  'rm -rf /tmp/x': 'dangerous',
  'mkfs.ext4 /dev/sda1': 'dangerous',
  'shutdown -h now': 'dangerous',
  'rm -r -f /tmp/x': 'dangerous',
  'touch /tmp/x': 'write',
  'echo hi > /tmp/x': 'write',
  'ls -la': 'read',
  'cat /etc/hosts': 'read',
  'echo "rm -rf /"': 'read',
  'echo "a > b"': 'read',
}

vi.mock('../../bindings/github.com/ys-ll/uniterm/app', () => ({
  ClassifyCommandRisk: vi.fn(
    async (cmd: string) => GO_VERDICTS[cmd] ?? 'read',
  ),
  ChatCompletion: vi.fn(),
  GetSkillFile: vi.fn(),
  ListSkillFiles: vi.fn(),
  SessionWrite: vi.fn(),
}))

vi.mock('./terminalManager', () => ({
  getManagedTerminal: vi.fn(),
}))

// Mock 所有 store：agent.ts 顶层 import 了这些 store，加载真实的
// settingsStore → settings.ts 会执行 `navigator` 顶层常量，在 node 测试
// 环境中不存在 navigator。getRisk 本身不依赖任何 store，mock 掉即可隔离。
vi.mock('../stores/aiStore', () => ({ useAIStore: vi.fn() }))
vi.mock('../stores/settingsStore', () => ({ useSettingsStore: vi.fn() }))
vi.mock('../stores/tabStore', () => ({ useTabStore: vi.fn() }))
vi.mock('../stores/panelStore', () => ({ usePanelStore: vi.fn() }))
vi.mock('../stores/sessionStore', () => ({ useSessionStore: vi.fn() }))
vi.mock('../stores/skillStore', () => ({ useSkillStore: vi.fn() }))
vi.mock('./mcpTools', () => ({
  loadRemoteMCPTools: vi.fn(),
  toAgentToolEntry: vi.fn(),
  callRemoteMCPTool: vi.fn(),
  isRemoteMCPTool: vi.fn(),
}))

import { getRisk, VALID_RISK } from './agent'

describe('getRisk (FE-P0-2 default-closed)', () => {
  it('returns the risk exactly when valid (read)', async () => {
    await expect(getRisk({ name: 'execute_command', input: { risk: 'read' } })).resolves.toBe('read')
  })

  it('returns the risk exactly when valid (write)', async () => {
    await expect(getRisk({ name: 'start_command', input: { risk: 'write' } })).resolves.toBe('write')
  })

  it('returns the risk exactly when valid (dangerous)', async () => {
    await expect(getRisk({ name: 'execute_command', input: { risk: 'dangerous' } })).resolves.toBe('dangerous')
  })

  it('defaults to dangerous when risk field is missing', async () => {
    await expect(getRisk({ name: 'execute_command', input: {} })).resolves.toBe('dangerous')
    await expect(getRisk({ name: 'start_command', input: {} })).resolves.toBe('dangerous')
  })

  it('defaults to dangerous when risk is an unknown string', async () => {
    await expect(getRisk({ name: 'execute_command', input: { risk: 'low' } })).resolves.toBe('dangerous')
    await expect(getRisk({ name: 'start_command', input: { risk: 'risky' } })).resolves.toBe('dangerous')
    // Case-sensitive — "READ" is not the same literal as "read".
    await expect(getRisk({ name: 'execute_command', input: { risk: 'READ' } })).resolves.toBe('dangerous')
  })

  it('defaults to dangerous when risk is null, an empty array, or wrong-typed', async () => {
    await expect(getRisk({ name: 'execute_command', input: { risk: null } })).resolves.toBe('dangerous')
    await expect(getRisk({ name: 'execute_command', input: { risk: [] } })).resolves.toBe('dangerous')
    await expect(getRisk({ name: 'execute_command', input: { risk: '' } })).resolves.toBe('dangerous')
    await expect(getRisk({ name: 'execute_command', input: { risk: 42 } })).resolves.toBe('dangerous')
    await expect(getRisk({ name: 'execute_command', input: { risk: { foo: 'bar' } } })).resolves.toBe('dangerous')
  })

  it('VALID_RISK exposes exactly the three literal risk levels', () => {
    expect([...VALID_RISK].sort()).toEqual(['dangerous', 'read', 'write'])
  })
})

describe('getRisk (纵深防御: max(modelRisk, localRisk))', () => {
  it('模型声明 read 但命令危险 → dangerous（localRisk 覆盖模型声明）', async () => {
    // prompt injection 场景：模型把 rm -rf 声明为 risk:"read" 试图绕过确认
    await expect(getRisk({ name: 'execute_command', input: { risk: 'read', command: 'rm -rf /tmp/x' } })).resolves.toBe('dangerous')
    await expect(getRisk({ name: 'execute_command', input: { risk: 'read', command: 'mkfs.ext4 /dev/sda1' } })).resolves.toBe('dangerous')
    await expect(getRisk({ name: 'execute_command', input: { risk: 'read', command: 'shutdown -h now' } })).resolves.toBe('dangerous')
  })

  it('模型声明 read 且命令只读 → read', async () => {
    await expect(getRisk({ name: 'execute_command', input: { risk: 'read', command: 'ls -la' } })).resolves.toBe('read')
    await expect(getRisk({ name: 'execute_command', input: { risk: 'read', command: 'cat /etc/hosts' } })).resolves.toBe('read')
  })

  it('模型声明 read 但命令写 → write（localRisk 升级）', async () => {
    await expect(getRisk({ name: 'execute_command', input: { risk: 'read', command: 'touch /tmp/x' } })).resolves.toBe('write')
    await expect(getRisk({ name: 'execute_command', input: { risk: 'read', command: 'echo hi > /tmp/x' } })).resolves.toBe('write')
  })

  it('模型声明 dangerous 且命令只读 → dangerous（modelRisk 保持）', async () => {
    await expect(getRisk({ name: 'execute_command', input: { risk: 'dangerous', command: 'ls -la' } })).resolves.toBe('dangerous')
  })

  it('模型声明 write 且命令危险 → dangerous（localRisk 升级到 dangerous）', async () => {
    await expect(getRisk({ name: 'execute_command', input: { risk: 'write', command: 'rm -rf /tmp/x' } })).resolves.toBe('dangerous')
  })

  it('命令缺失时退化为纯模型声明（command 非字符串 → localRisk=read）', async () => {
    await expect(getRisk({ name: 'execute_command', input: { risk: 'write' } })).resolves.toBe('write')
    await expect(getRisk({ name: 'execute_command', input: { risk: 'read', command: 42 } })).resolves.toBe('read')
  })

  it('引号内模式不误报：模型声明 read + echo "rm -rf /" → read', async () => {
    await expect(getRisk({ name: 'execute_command', input: { risk: 'read', command: 'echo "rm -rf /"' } })).resolves.toBe('read')
    await expect(getRisk({ name: 'execute_command', input: { risk: 'read', command: 'echo "a > b"' } })).resolves.toBe('read')
  })

  it('分开 flag 漏报修复：rm -r -f → dangerous', async () => {
    await expect(getRisk({ name: 'execute_command', input: { risk: 'read', command: 'rm -r -f /tmp/x' } })).resolves.toBe('dangerous')
  })

  it('start_command 同样应用 localRisk', async () => {
    await expect(getRisk({ name: 'start_command', input: { risk: 'read', command: 'rm -rf /tmp/x' } })).resolves.toBe('dangerous')
    await expect(getRisk({ name: 'start_command', input: { risk: 'read', command: 'ls -la' } })).resolves.toBe('read')
  })
})
