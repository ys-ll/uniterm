import { beforeEach, describe, expect, it, vi } from 'vitest'
import type { AIModelConfig } from '../types/settings'

const { settings, local, ai } = vi.hoisted(() => ({
  settings: { activeModel: undefined as AIModelConfig | undefined },
  local: { state: { ai: { modelPreferences: {} as Record<string, any> } } },
  ai: { currentSessionId: 'session' },
}))
vi.mock('@wailsio/runtime', () => ({ Events: { On: vi.fn(() => () => {}) } }))
vi.mock('../../bindings/github.com/ys-ll/uniterm/app', () => ({ ChatCompletion: vi.fn() }))
vi.mock('../stores/settingsStore', () => ({ useSettingsStore: () => settings }))
vi.mock('../stores/localStateStore', () => ({ useLocalStateStore: () => local }))
vi.mock('../stores/aiStore', () => ({ useAIStore: () => ai }))
import { Events } from '@wailsio/runtime'
import { ChatCompletion } from '../../bindings/github.com/ys-ll/uniterm/app'
import { captureChatConfiguration, chat } from './llm'

beforeEach(() => {
  vi.clearAllMocks()
  settings.activeModel = { id: 'm', name: 'Model', apiKey: 'test-key', baseURL: 'https://gateway.example/v1', protocol: 'responses', model: 'alias' }
  local.state.ai.modelPreferences = {}
  vi.mocked(ChatCompletion).mockResolvedValue(JSON.stringify({ role: 'assistant', content: [{ type: 'text', text: 'ok' }] }))
})

it('forwards the stop reason without losing partial text', async () => {
  vi.mocked(ChatCompletion).mockResolvedValueOnce(JSON.stringify({
    content: [{ type: 'text', text: 'Writing:' }], stop_reason: 'max_tokens'
  }))
  const onStopReason = vi.fn()
  const onChunk = vi.fn()
  await chat({ system: 'rules', messages: [], onChunk, onStopReason })
  expect(onChunk).toHaveBeenCalledWith('Writing:')
  expect(onStopReason).toHaveBeenCalledWith('max_tokens')
})

describe('model request timeout', () => {
  it.each([[undefined, 600], [0, 600], [-1, 600], [86401, 600], [NaN, 600], [1.5, 600], [1200, 1200]])('sends the normalized timeout (%s) as backend-only metadata', async (value, expected) => {
    Object.assign(settings.activeModel!, { requestTimeoutSeconds: value })
    const configuration = captureChatConfiguration()!
    Object.assign(settings.activeModel!, { requestTimeoutSeconds: 60 })
    await chat({ system: 'rules', messages: [], configuration })
    const body = JSON.parse(vi.mocked(ChatCompletion).mock.calls[0][3])
    expect(body.request_timeout_seconds).toBe(expected)
  })
})

describe('request identity and retry policy', () => {
  it('keeps retries opt-in for shared chat callers', async () => {
    await chat({ system: 'rules', messages: [] })
    const body = JSON.parse(vi.mocked(ChatCompletion).mock.calls[0][3])
    expect(body.client_request_id).toBeTruthy()
    expect(body.retry_count).toBeUndefined()
    expect(body.retry_interval_seconds).toBeUndefined()
  })

  it('forwards only matching request events and cleans up subscriptions on failure', async () => {
    const callbacks = new Map<string, (event: any) => void>()
    const unsubscribe = vi.fn()
    vi.mocked(Events.On).mockImplementationOnce((name: any, callback: any) => {
      callbacks.set(name, callback); return unsubscribe
    }).mockImplementationOnce((name: any, callback: any) => {
      callbacks.set(name, callback); return unsubscribe
    }).mockImplementationOnce((name: any, callback: any) => {
      callbacks.set(name, callback); return unsubscribe
    })
    const onRetry = vi.fn()
    const onRequestError = vi.fn()
    vi.mocked(ChatCompletion).mockImplementationOnce(async (...args: Parameters<typeof ChatCompletion>) => {
      const body = JSON.parse(args[3] as string)
      expect(body).toMatchObject({ client_request_id: 'mine', retry_count: 5, retry_interval_seconds: 2 })
      expect(args[7]).toBe('frozen-session')
      callbacks.get('ai:retry')!({ data: { requestId: 'other' } })
      callbacks.get('ai:request-error')!({ data: { requestId: 'other' } })
      expect(onRetry).not.toHaveBeenCalled()
      expect(onRequestError).not.toHaveBeenCalled()
      callbacks.get('ai:retry')!({ data: { requestId: 'mine', retryNumber: 1, maxRetries: 5, delaySeconds: 2 } })
      callbacks.get('ai:request-error')!({ data: { requestId: 'mine', outputObserved: false, retriesExhausted: true } })
      throw new Error('HTTP 503')
    })
    await expect(chat({ system: 'rules', messages: [], requestId: 'mine', sessionId: 'frozen-session',
      retry: { count: 5, intervalSeconds: 2 }, onRetry, onRequestError })).rejects.toThrow()
    expect(onRetry).toHaveBeenCalledOnce()
    expect(onRequestError).toHaveBeenCalledOnce()
    expect(unsubscribe).toHaveBeenCalledTimes(3)
  })
})

describe('chat reasoning controls', () => {
  it('does not send controls when the user selects model defaults', async () => {
    await chat({ system: 'rules', messages: [] })
    const body = JSON.parse(vi.mocked(ChatCompletion).mock.calls[0][3])
    expect(body.reasoning).toBeUndefined()
    expect(body.thinking).toBeUndefined()
  })

  it('freezes model and reasoning settings across tool steps', async () => {
    local.state.ai.modelPreferences.m = { reasoningEffort: 'high' }
    const configuration = captureChatConfiguration()!
    settings.activeModel!.model = 'different-model'
    local.state.ai.modelPreferences.m.reasoningEffort = 'low'
    await chat({ system: 'rules', messages: [], configuration })
    await chat({ system: 'rules', messages: [], configuration })
    for (const call of vi.mocked(ChatCompletion).mock.calls) {
      expect(call[2]).toBe('alias')
      expect(JSON.parse(call[3]).reasoning).toEqual({ effort: 'high' })
    }
  })

  it('surfaces unsupported parameters without retrying or changing saved choices', async () => {
    const preference = { reasoningEffort: 'max' }
    local.state.ai.modelPreferences.m = preference
    vi.mocked(ChatCompletion).mockRejectedValueOnce(new Error('HTTP 400: {"error":{"code":"unsupported_parameter","param":"reasoning.effort","message":"Reasoning effort max is not supported"}}'))
    await expect(chat({ system: 'rules', messages: [] })).rejects.toThrow('Reasoning effort max is not supported')
    expect(ChatCompletion).toHaveBeenCalledTimes(1)
    expect(local.state.ai.modelPreferences.m).toEqual(preference)
  })
})
