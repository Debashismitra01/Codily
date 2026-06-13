import { useEffect, useState } from 'react'
import Link from 'next/link'
import { DEFAULT_TENANT_ID, getActiveTenantId, getActiveTenantRole, setActiveTenant } from '../lib/tenant'
import { authLoginUrl, getCurrentUser, logout, setDevTenantHeaders, switchProject } from '../lib/api'

export default function Header() {
  const [tenantId, setTenantId] = useState(DEFAULT_TENANT_ID)
  const [session, setSession] = useState(null)
  const [projects, setProjects] = useState([])

  useEffect(() => {
    setTenantId(getActiveTenantId())
    getCurrentUser()
      .then((user) => {
        if (user?.provider) {
          setDevTenantHeaders(false)
          setSession(user)
          setProjects(user.projects || [])
          if (user.tenant_id) setTenantId(user.tenant_id)
        } else {
          setDevTenantHeaders(true)
          setSession(null)
          setProjects([])
        }
      })
      .catch(() => {
        setDevTenantHeaders(true)
        setSession(null)
        setProjects([])
      })
  }, [])

  function handleDevTenantChange(event) {
    const nextTenant = event.target.value
    setTenantId(nextTenant)
    setActiveTenant(nextTenant, getActiveTenantRole())
    window.location.reload()
  }

  async function handleProjectChange(event) {
    const nextTenant = event.target.value
    if (!nextTenant || nextTenant === tenantId) return
    await switchProject(nextTenant)
    window.location.reload()
  }

  async function handleLogout() {
    await logout()
    setDevTenantHeaders(true)
    setSession(null)
    window.location.reload()
  }

  const role = session?.role || getActiveTenantRole()
  const isAuthenticated = Boolean(session?.provider)

  return (
    <header className="site-header">
      <div className="brand">
        <img className="brand-mark" src="/logo/codily.jpg" alt="" aria-hidden="true" />
        <div>
          <Link href="/">Codily</Link>
          <div className="tag">Builder-bright job control for engineering teams</div>
        </div>
      </div>
      <nav>
        <Link href="/">Dashboard</Link>
        <Link href="/sdk">SDKs</Link>
        <Link href="/settings">Team</Link>
        <Link href="/admin">Admin</Link>
        {isAuthenticated ? (
          <>
            {projects.length ? (
              <label className="tenant-switcher">
                <span>Project</span>
                <select value={tenantId} onChange={handleProjectChange} aria-label="Active project">
                  {projects.map((project) => (
                    <option key={project.tenant_id} value={project.tenant_id}>
                      {project.organization} / {project.project}
                    </option>
                  ))}
                </select>
              </label>
            ) : (
              <Link href="/settings" className="btn-secondary">Create project</Link>
            )}
            <span className="role-badge" aria-label="Your role">{role}</span>
            {session.name || session.email ? (
              <span className="user-chip">{session.name || session.email}</span>
            ) : null}
            <button type="button" className="btn-secondary" onClick={handleLogout}>Sign out</button>
          </>
        ) : (
          <>
            <label className="tenant-switcher">
              <span>Tenant</span>
              <select value={tenantId} onChange={handleDevTenantChange} aria-label="Active tenant">
                <option value="demo">demo</option>
                <option value="acme">acme</option>
                <option value="northstar">northstar</option>
                <option value="ops">ops</option>
              </select>
            </label>
            <div className="auth-actions">
              <a href={authLoginUrl('github')} className="btn-secondary">GitHub</a>
              <a href={authLoginUrl('gcp')} className="btn-secondary">Google</a>
            </div>
          </>
        )}
        <Link href="/submit" className="btn">Submit job</Link>
      </nav>
    </header>
  )
}
