// @vitest-environment jsdom
import { createApp, nextTick } from 'vue'
import { expect, it, vi } from 'vitest'
import { installGlobalListener, loadKeybindings, uninstallGlobalListener } from './composables/useKeyboardShortcuts'
import LockRoot from './LockRoot.vue'
import AppLockSettings from './components/AppLockSettings.vue'
import { lockNow, lockState, setupRequested } from './stores/appLock'

const api = vi.hoisted(() => ({
  init: vi.fn(),
  minimise: vi.fn(),
  maximise: vi.fn(),
  quit: vi.fn(),
  mode: 'independent',
  encryption: 'keychain',
  system: true,
  idleEnabled: false, idleMinutes: 5,
  SetAppLock: vi.fn(async (policy: { mode: string, startup: boolean, system: boolean, idleEnabled: boolean, idleMinutes: number }) => {
    Object.assign(api, policy)
  }),
  locked: true,
  startup: true,
  UnlockApp: vi.fn(async (password: string, _trust: boolean) => {
    if (password !== 'correct') throw new Error('incorrect')
    api.locked = api.startup = false
  }),
  LockApp: vi.fn(async () => { api.locked = true }),
}))

vi.mock('element-plus', () => ({ ElMessage: { success: vi.fn() } }))
vi.mock('./App.vue', () => ({ default: { template: '<main>Session</main>' } }))
vi.mock('./i18n', () => ({ t: (key: string) => key, useI18n: () => ({ t: (key: string) => key }) }))
vi.mock('./services/webSftpBridge', () => ({ isWebServerMode: async () => false }))
vi.mock('./utils/platform', () => ({ isMobilePlatform: () => false, detectPlatformSync: () => 'windows' }))
vi.mock('./stores/settingsStore', () => ({ useSettingsStore: () => ({ init: api.init }) }))
vi.mock('./stores/credentialStore', () => ({
  useCredentialStore: () => ({ status: { unlocked: true, mode: api.encryption } }),
}))
vi.mock('@wailsio/runtime', () => ({
  Events: { On: vi.fn() },
  Window: { Minimise: api.minimise, ToggleMaximise: api.maximise, IsMaximised: async () => false },
}))
vi.mock('../bindings/github.com/ys-ll/uniterm/app', () => ({
  GetAppLock: async () => ({
    locked: api.locked, startup: api.startup, systemTitleBar: false,
    policy: { mode: api.mode, startup: api.startup, system: api.mode !== 'off' && api.system, idleEnabled: api.idleEnabled, idleMinutes: api.idleMinutes },
  }),
  SetAppLock: api.SetAppLock, UnlockApp: api.UnlockApp, LockApp: api.LockApp, QuitApp: api.quit,
}))

it('defers loading until verified, preserves sessions and blocks shortcuts while locked', async () => {
  const root = document.createElement('div')
  document.body.append(root)
  const app = createApp(LockRoot)
  const shortcut = vi.fn()
  document.addEventListener('keydown', shortcut)
  try {
    app.component('ElDialog', { render: () => null })
    app.mount(root)
    const dialog = root.querySelector('dialog')!
    dialog.showModal = () => { dialog.open = true }
    dialog.close = () => { dialog.open = false }
    await vi.waitFor(() => expect(dialog.open).toBe(true))
    const controls = dialog.querySelector('#lock-window-controls')!
    expect(controls.querySelectorAll('button')).toHaveLength(3)
    controls.querySelector<HTMLButtonElement>('.minimise')!.click()
    controls.querySelector<HTMLButtonElement>('.maximise')!.click()
    controls.querySelector<HTMLButtonElement>('.close')!.click()
    expect(api.minimise).toHaveBeenCalledOnce()
    expect(api.maximise).toHaveBeenCalledOnce()
    expect(api.quit).toHaveBeenCalledOnce()
    expect(dialog.open).toBe(true)
    lockState.value.systemTitleBar = true
    await nextTick()
    expect(controls.querySelector('button')).toBeNull()
    lockState.value.systemTitleBar = false
    expect(api.init).not.toHaveBeenCalled()
    expect(root.querySelector('main')).toBeNull()
    const input = root.querySelector<HTMLInputElement>('input[type=password]')!
    expect(input.placeholder).toBe('appLock.password')
    function submit(value: string) {
      input.value = value
      input.dispatchEvent(new Event('input'))
      root.querySelector('form')!.dispatchEvent(new Event('submit', { cancelable: true }))
    }
    submit('wrong')
    await vi.waitFor(() => expect(root.querySelector('[role=alert]')).toBeTruthy())
    expect(dialog.open).toBe(true)
    root.querySelector<HTMLInputElement>('input[type=checkbox]')!.click()
    submit('correct')
    await vi.waitFor(() => expect(dialog.open).toBe(false))
    expect(api.UnlockApp).toHaveBeenCalledWith('correct', true)
    expect(api.init).toHaveBeenCalledTimes(1)
    const session = root.querySelector('main')
    expect(session).toBeTruthy()
    // App.vue is stubbed here. Install its normal shortcut dispatcher with a custom binding.
    loadKeybindings({ lockApp: { ctrl: true, shift: true, alt: false, key: 'y' } },
      { lockApp: lockNow } as unknown as Parameters<typeof loadKeybindings>[1])
    installGlobalListener()
    document.dispatchEvent(new KeyboardEvent('keydown', { ctrlKey: true, altKey: true, code: 'KeyL', key: 'l' }))
    expect(api.LockApp).not.toHaveBeenCalled()
    expect(shortcut).toHaveBeenCalledTimes(1)
    shortcut.mockClear()
    document.dispatchEvent(new KeyboardEvent('keydown', { ctrlKey: true, shiftKey: true, key: 'Y' }))
    await vi.waitFor(() => expect(dialog.open).toBe(true))
    expect(root.querySelector('input[type=checkbox]')).toBeNull()
    input.dispatchEvent(new KeyboardEvent('keydown', { bubbles: true, key: 'x' }))
    expect(shortcut).not.toHaveBeenCalled()
    submit('correct')
    await vi.waitFor(() => expect(dialog.open).toBe(false))
    expect(root.querySelector('main')).toBe(session)
    expect(api.init).toHaveBeenCalledTimes(1)
  } finally {
    uninstallGlobalListener()
    document.removeEventListener('keydown', shortcut)
    app.unmount()
    root.remove()
  }
})

it.each(['keychain', 'master-password'])('shows only mode and password fields for %s on first lock', async encryption => {
  api.encryption = encryption
  api.SetAppLock.mockClear()
  api.locked = api.startup = false
  api.mode = 'off'
  api.LockApp.mockClear()
  const root = document.createElement('div')
  document.body.append(root)
  const app = createApp(LockRoot)
  registerFormControls(app)
  try {
    app.mount(root)
    const dialog = root.querySelector('dialog')!
    dialog.showModal = () => { dialog.open = true }
    dialog.close = () => { dialog.open = false }
    await vi.waitFor(() => expect(root.querySelector('main')).toBeTruthy())
    await lockNow()
    expect(api.LockApp).not.toHaveBeenCalled()
    await vi.waitFor(() => expect(root.querySelector('.lock-setup')).toBeTruthy())
    const form = root.querySelector('.lock-setup')!
    expect(form.querySelectorAll('option')).toHaveLength(2)
    expect(form.textContent).toContain('appLock.mode')
    expect(root.querySelector('footer')?.textContent).toContain('appLock.saveLock')
    expect(form.textContent).not.toMatch(/appLock\.(startup|idle|system)/)
    const independent = encryption === 'keychain'
    expect(form.querySelector('option[value=master]')?.textContent).toContain('appLock.masterHint')
    expect(form.querySelector('option[value=master]')?.hasAttribute('disabled')).toBe(independent)
    const fields = form.querySelectorAll('input')
    expect(fields).toHaveLength(independent ? 2 : 1)
    function fill(field: HTMLInputElement, value: string) {
      field.value = value
      field.dispatchEvent(new Event('input'))
    }
    fill(fields[0], 'secret')
    if (independent) {
      fill(fields[1], 'mismatch')
      form.dispatchEvent(new Event('submit', { cancelable: true }))
      expect(api.SetAppLock).not.toHaveBeenCalled()
      fill(fields[1], 'secret')
    }
    await nextTick()
    root.querySelector<HTMLButtonElement>('footer button:last-child')!.click()
    await vi.waitFor(() => expect(dialog.open).toBe(true))
    expect(api.SetAppLock).toHaveBeenCalledWith({ mode: independent ? 'independent' : 'master', startup: false, system: false, idleEnabled: false, idleMinutes: 5 }, '', 'secret')
    expect(api.LockApp).toHaveBeenCalledTimes(1)
    expect(setupRequested.value).toBe(false)
  } finally {
    app.unmount()
    root.remove()
  }
})

function registerFormControls(app: ReturnType<typeof createApp>) {
  app.component('ElDialog', { template: '<div><slot /><footer><slot name="footer" /></footer></div>' })
  app.component('ElForm', { template: '<form><slot /></form>' })
  app.component('ElFormItem', { props: ['label'], template: '<div>{{ label }}<slot /></div>' })
  app.component('ElInput', {
    props: ['modelValue'], emits: ['update:modelValue'],
    template: '<input :value="modelValue" @input="$emit(\'update:modelValue\', $event.target.value)" />',
  })
  app.component('ElSelect', {
    props: ['modelValue'], emits: ['change'],
    template: '<select :value="modelValue" @change="$emit(\'change\', $event.target.value)"><slot /></select>',
  })
  app.component('ElOption', { template: '<option><slot /></option>' })
  app.component('ElButton', { props: ['type'], template: '<button type="button"><slot /></button>' })
}

it('requires authentication for every switch, timeout, password change and deletion', async () => {
  api.SetAppLock.mockClear()
  api.mode = 'independent'
  api.system = true
  api.encryption = 'keychain'
  api.locked = api.startup = false
  lockState.value = { locked: false, startup: false, systemTitleBar: false, policy: { mode: 'independent', startup: false, system: true, idleEnabled: false, idleMinutes: 5 } }
  const root = document.createElement('div')
  document.body.append(root)
  const app = createApp(AppLockSettings)
  registerFormControls(app)
  app.component('ElSwitch', {
    props: ['modelValue'], emits: ['change'],
    template: '<button type="button" @click="$emit(\'change\', !modelValue)" />',
  })
  app.component('ElInputNumber', {
    props: ['modelValue'], emits: ['change'],
    template: '<input type="number" :value="modelValue" @change="$emit(\'change\', +$event.target.value)" />',
  })
  try {
    app.mount(root)
    expect(root.querySelector('input[type=password]')).toBeNull()
    async function confirmSetting() {
      await nextTick()
      const input = root.querySelector<HTMLInputElement>('input[type=password]')!
      const confirm = root.querySelector<HTMLButtonElement>('.lock-options + div footer button:last-child')!
      expect(confirm.disabled).toBe(true)
      input.value = 'old'
      input.dispatchEvent(new Event('input'))
      await nextTick()
      confirm.click()
      await vi.waitFor(() => expect(root.querySelector('input[type=password]')).toBeNull())
    }
    const toggle = (name: string) => root.querySelector<HTMLButtonElement>('[aria-label="appLock.' + name + '"]')!.click()
    toggle('startup')
    await nextTick()
    expect(api.SetAppLock).not.toHaveBeenCalled()
    await confirmSetting()
    expect(root.querySelector('.lock-options footer')).toBeNull()
    expect(api.SetAppLock).toHaveBeenCalledWith(expect.objectContaining({ startup: true }), 'old', '')
    toggle('system')
    await confirmSetting()
    expect(lockState.value.policy.system).toBe(false)
    expect(root.querySelector('input[type=number]')).toBeNull()
    toggle('idle')
    await confirmSetting()
    const idle = root.querySelector<HTMLInputElement>('input[type=number]')!
    expect([idle.min, idle.value, idle.max]).toEqual(['1', '5', '1440'])
    idle.value = '10'
    idle.dispatchEvent(new Event('change'))
    expect(lockState.value.policy.idleMinutes).toBe(5)
    await confirmSetting()
    expect(lockState.value.policy.idleMinutes).toBe(10)
    toggle('idle')
    await confirmSetting()
    expect(root.querySelector('input[type=number]')).toBeNull()
    toggle('idle')
    await confirmSetting()
    expect(root.querySelector<HTMLInputElement>('input[type=number]')!.value).toBe('10')
    const change = root.querySelector<HTMLButtonElement>('.setting-card button')!
    expect(change.textContent).toBe('appLock.change')
    change.click()
    await nextTick()
    const fields = root.querySelectorAll<HTMLInputElement>('input[type=password]')
    expect(fields).toHaveLength(3)
    expect(root.querySelector('.lock-options input[type=password]')).toBeNull()
    fields.forEach((input, i) => {
      input.value = i === 0 ? 'old' : 'new'
      input.dispatchEvent(new Event('input'))
    })
    await nextTick()
    root.querySelector<HTMLButtonElement>('.lock-options + div footer button:last-child')!.click()
    await vi.waitFor(() => expect(root.querySelector('input[type=password]')).toBeNull())
    expect(api.SetAppLock).toHaveBeenCalledWith(expect.objectContaining({ startup: true, idleEnabled: true, idleMinutes: 10 }), 'old', 'new')
    root.querySelector<HTMLButtonElement>('[aria-label="appLock.startup"]')!.click()
    await nextTick()
    expect(root.querySelectorAll('input[type=password]')).toHaveLength(1)
    root.querySelector<HTMLButtonElement>('.lock-options + div footer button')!.click()
    await nextTick()
    const remove = root.querySelector<HTMLButtonElement>('.password-actions button:last-child')!
    expect(remove.textContent).toBe('appLock.delete')
    remove.click()
    await nextTick()
    const confirmDelete = root.querySelector<HTMLButtonElement>('.lock-options + div footer button:last-child')!
    expect(confirmDelete.textContent?.trim()).toBe('common.delete')
    expect(confirmDelete.disabled).toBe(true)
    expect(root.querySelectorAll('input[type=password]')).toHaveLength(1)
    const password = root.querySelector<HTMLInputElement>('input[type=password]')!
    password.value = 'new'
    password.dispatchEvent(new Event('input'))
    await nextTick()
    expect(confirmDelete.disabled).toBe(false)
    confirmDelete.click()
    await vi.waitFor(() => expect(root.querySelector('.password-actions')).toBeNull())
    expect(api.SetAppLock).toHaveBeenLastCalledWith({ mode: 'off', startup: false, system: false, idleEnabled: false, idleMinutes: 5 }, 'new', '')
    const select = root.querySelector('select')!
    select.value = 'independent'
    select.dispatchEvent(new Event('change'))
    await nextTick()
    expect(root.querySelectorAll('input[type=password]')).toHaveLength(2)
    root.querySelector<HTMLButtonElement>('footer button')!.click()
    await nextTick()
    expect(root.querySelector('input[type=password]')).toBeNull()
    expect(lockState.value.policy.mode).toBe('off')
  } finally {
    app.unmount()
    root.remove()
  }
})

it('starts a full new idle interval when a shorter timeout is confirmed', async () => {
  vi.useFakeTimers()
  api.LockApp.mockClear()
  api.mode = 'independent'
  api.locked = api.startup = false
  api.idleEnabled = true
  api.idleMinutes = 10
  const root = document.createElement('div')
  document.body.append(root)
  const app = createApp(LockRoot)
  try {
    app.mount(root)
    const dialog = root.querySelector('dialog')!
    dialog.showModal = () => { dialog.open = true }
    dialog.close = () => { dialog.open = false }
    await vi.advanceTimersByTimeAsync(120000)
    expect(api.LockApp).not.toHaveBeenCalled()
    api.idleMinutes = 1
    lockState.value.policy.idleMinutes = 1
    await vi.advanceTimersByTimeAsync(59999)
    expect(api.LockApp).not.toHaveBeenCalled()
    await vi.advanceTimersByTimeAsync(1)
    expect(api.LockApp).toHaveBeenCalledTimes(1)
    expect(dialog.open).toBe(true)
  } finally {
    app.unmount()
    root.remove()
    vi.useRealTimers()
  }
})
