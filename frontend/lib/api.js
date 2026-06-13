import axios from 'axios'
import { getActiveTenantId, getActiveTenantRole } from './tenant'

const baseURL = process.env.NEXT_PUBLIC_API_URL || 'http://localhost:55221'

export const api = axios.create({ baseURL, withCredentials: true })

let devHeadersEnabled = true

export function setDevTenantHeaders(enabled) {
  devHeadersEnabled = enabled
}

api.interceptors.request.use((config) => {
  if (!devHeadersEnabled) return config
  config.headers = config.headers || {}
  config.headers['X-Tenant-ID'] = getActiveTenantId()
  config.headers['X-Tenant-Role'] = getActiveTenantRole()
  return config
})

export async function listJobs(params) {
  const res = await api.get('/jobs', { params })
  return res.data
}

export async function getJob(id) {
  const res = await api.get(`/jobs/${id}`)
  return res.data
}

export async function submitJob(payload) {
  const res = await api.post('/jobs', payload)
  return res.data
}

export async function requeueJob(id) {
  const res = await api.post(`/jobs/${id}/requeue`)
  return res.data
}

export async function getCurrentUser() {
  const res = await api.get('/auth/me')
  return res.data
}

export async function logout() {
  const res = await api.post('/auth/logout')
  return res.data
}

export async function switchProject(tenantId) {
  const res = await api.post('/auth/session', { tenant_id: tenantId })
  return res.data
}

export async function listProjects() {
  const res = await api.get('/projects')
  return res.data
}

export async function createOrganization(name) {
  const res = await api.post('/organizations', { name })
  return res.data
}

export async function createProject(orgId, name) {
  const res = await api.post(`/organizations/${orgId}/projects`, { name })
  return res.data
}

export async function inviteMember(orgId, payload) {
  const res = await api.post(`/organizations/${orgId}/invites`, payload)
  return res.data
}

export function authLoginUrl(provider) {
  return `${baseURL.replace(/\/$/, '')}/auth/${provider}/login`
}
