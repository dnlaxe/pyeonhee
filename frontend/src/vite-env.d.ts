/// <reference types="vite/client" />

interface ImportMetaEnv {
  readonly VITE_BOT_CHECK?: string;
  readonly VITE_PAYMENT?: string;
  readonly VITE_PINS_ENABLED?: string;
}

interface ImportMeta {
  readonly env: ImportMetaEnv;
}
