import '@wailsio/runtime'

// main.go re-emits native drops as application events with these file paths.
declare module '@wailsio/runtime' {
  namespace Events {
    interface CustomEvents {
      'common:WindowFilesDropped': {
        x: number
        y: number
        elementId: string
        filenames: string[]
      }
    }
  }
}
