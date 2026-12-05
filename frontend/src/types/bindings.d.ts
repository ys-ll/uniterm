// Wails v3 generates plain-JS bindings (no .d.ts). Declaring the modules as
// any keeps the generated layer out of type-check scope; the call sites
// annotate their own shapes.
declare module '*/bindings/github.com/ys-ll/uniterm/app';
declare module '*/bindings/github.com/ys-ll/uniterm/backend/store/models';
declare module '*/bindings/github.com/ys-ll/uniterm/backend/sync/models';

declare module '*/bindings/github.com/ys-ll/uniterm/backend/database/models' {
  export class ScriptResult {
    executed: number
    failedLine: number
    failedSql: string
    error: string
    affectedTotal: number
  }
}

declare module '*/vendor/spice-html5.js' {
  interface SpiceMainConnOptions {
    uri: string
    password: string
    screen_id: string
    onerror?: (error: unknown) => void
    onsuccess?: () => void
  }
  export class SpiceMainConn {
    constructor(options: SpiceMainConnOptions)
  }
}

declare module 'cronstrue/locales/zh_CN'
