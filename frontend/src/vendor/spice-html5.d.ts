export class SpiceMainConn {
  constructor(options: {
    uri: string
    password: string
    screen_id: string
    onsuccess: () => void
    onerror: (error: unknown) => void
  })
  state: string
  stop(): void
}
