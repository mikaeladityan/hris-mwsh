/// <reference types="vite/client" />

interface ImportMetaEnv {
  readonly VITE_BRAND_NAME?: string
  readonly VITE_APP_ENV?: string
  readonly VITE_PO_PRINT_COMPANY_NAME?: string
  readonly VITE_PO_PRINT_ADDRESS?: string
  readonly VITE_PO_PRINT_PHONE?: string
  readonly VITE_PO_PRINT_EMAIL?: string
}

interface ImportMeta {
  readonly env: ImportMetaEnv
}
