/// <reference types="vite/client" />

/** Version of the web app, injected at build time. */
declare const __APP_VERSION__: string

interface ImportMetaEnv {
  readonly VITE_GOOGLE_CLIENT_ID?: string
  readonly VITE_DEV_LOGIN?: string
}
