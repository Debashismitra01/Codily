export const DEFAULT_TENANT_ID = process.env.NEXT_PUBLIC_DEFAULT_TENANT_ID || 'demo'
export const DEFAULT_TENANT_ROLE = process.env.NEXT_PUBLIC_DEFAULT_TENANT_ROLE || 'owner'

export const TENANT_STORAGE_KEY = 'codily_tenant'
export const ROLE_STORAGE_KEY = 'codily_role'

function readBrowserStorage(key, fallback) {
  if (typeof window === 'undefined') return fallback
  return window.localStorage.getItem(key) || fallback
}

export function getActiveTenantId() {
  return readBrowserStorage(TENANT_STORAGE_KEY, DEFAULT_TENANT_ID)
}

export function getActiveTenantRole() {
  return readBrowserStorage(ROLE_STORAGE_KEY, DEFAULT_TENANT_ROLE)
}

export function setActiveTenant(id, role = getActiveTenantRole()) {
  if (typeof window === 'undefined') return
  window.localStorage.setItem(TENANT_STORAGE_KEY, id)
  window.localStorage.setItem(ROLE_STORAGE_KEY, role)
}