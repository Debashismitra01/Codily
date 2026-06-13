import { useEffect, useState } from 'react'
import Layout from '../components/Layout'
import {
  createOrganization,
  createProject,
  getCurrentUser,
  inviteMember,
} from '../lib/api'

const INVITE_ROLES = ['admin', 'operator', 'viewer']

export default function SettingsPage() {
  const [user, setUser] = useState(null)
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState(null)
  const [orgName, setOrgName] = useState('')
  const [projectName, setProjectName] = useState('')
  const [inviteEmail, setInviteEmail] = useState('')
  const [inviteRole, setInviteRole] = useState('operator')
  const [inviteProjectId, setInviteProjectId] = useState('')
  const [busy, setBusy] = useState('')

  async function refreshUser() {
    const data = await getCurrentUser()
    setUser(data)
    return data
  }

  useEffect(() => {
    refreshUser()
      .catch((err) => setError(err.message || 'Unable to load account'))
      .finally(() => setLoading(false))
  }, [])

  const projects = user?.projects || []
  const activeProject = projects.find((project) => project.tenant_id === user?.tenant_id) || projects[0]
  const activeOrgId = activeProject?.organization_id
  const canManage = user?.role === 'owner' || user?.role === 'admin'

  async function handleCreateOrg(event) {
    event.preventDefault()
    setBusy('org')
    setError(null)
    try {
      await createOrganization(orgName.trim())
      setOrgName('')
      await refreshUser()
      window.location.reload()
    } catch (err) {
      setError(err.response?.data?.error || err.message || 'Unable to create organization')
    } finally {
      setBusy('')
    }
  }

  async function handleCreateProject(event) {
    event.preventDefault()
    if (!activeOrgId) return
    setBusy('project')
    setError(null)
    try {
      await createProject(activeOrgId, projectName.trim())
      setProjectName('')
      await refreshUser()
      window.location.reload()
    } catch (err) {
      setError(err.response?.data?.error || err.message || 'Unable to create project')
    } finally {
      setBusy('')
    }
  }

  async function handleInvite(event) {
    event.preventDefault()
    if (!activeOrgId) return
    setBusy('invite')
    setError(null)
    try {
      const payload = {
        email: inviteEmail.trim(),
        role: inviteRole,
      }
      if (inviteProjectId) {
        payload.project_id = inviteProjectId
      }
      await inviteMember(activeOrgId, payload)
      setInviteEmail('')
      setError(null)
    } catch (err) {
      setError(err.response?.data?.error || err.message || 'Unable to send invite')
    } finally {
      setBusy('')
    }
  }

  if (loading) {
    return (
      <Layout>
        <div className="empty-state">Loading team settings...</div>
      </Layout>
    )
  }

  if (!user?.provider) {
    return (
      <Layout>
        <div className="hero">
          <div className="hero-copy">
            <div className="eyebrow">Team</div>
            <h1>Sign in to manage projects</h1>
            <p>Create an organization, invite teammates, and assign roles after you authenticate with GitHub or Google.</p>
          </div>
        </div>
      </Layout>
    )
  }

  return (
    <Layout>
      <div className="hero">
        <div className="hero-copy">
          <div className="eyebrow">Team</div>
          <h1>Projects, roles, and invites</h1>
          <p>
            Log in, create a project to become the owner, then invite teammates as admin, operator, or viewer.
            Roles come from the backend — not manual selectors.
          </p>
        </div>
        <div className="hero-stats">
          <strong>{user?.role || 'none'}</strong>
          <span>your role</span>
        </div>
      </div>

      {error ? (
        <div className="empty-state empty-state-error" role="alert">
          <strong>Something went wrong</strong>
          <p>{error}</p>
        </div>
      ) : null}

      {user?.needs_setup ? (
        <section className="panel settings-panel">
          <div className="panel-head">
            <div>
              <div className="eyebrow">Step 1</div>
              <h2>Create your organization</h2>
            </div>
          </div>
          <p className="settings-copy">You are signed in. Create an organization and default project to become the owner.</p>
          <form className="settings-form" onSubmit={handleCreateOrg}>
            <label>
              Organization name
              <input value={orgName} onChange={(event) => setOrgName(event.target.value)} placeholder="Acme Engineering" required />
            </label>
            <button type="submit" className="btn" disabled={busy === 'org'}>
              {busy === 'org' ? 'Creating...' : 'Create organization'}
            </button>
          </form>
        </section>
      ) : null}

      {!user?.needs_setup && canManage ? (
        <>
          <section className="panel settings-panel">
            <div className="panel-head">
              <div>
                <div className="eyebrow">Step 2</div>
                <h2>Create another project</h2>
              </div>
            </div>
            <form className="settings-form" onSubmit={handleCreateProject}>
              <label>
                Project name
                <input value={projectName} onChange={(event) => setProjectName(event.target.value)} placeholder="Production queue" required />
              </label>
              <button type="submit" className="btn" disabled={busy === 'project'}>
                {busy === 'project' ? 'Creating...' : 'Create project'}
              </button>
            </form>
          </section>

          <section className="panel settings-panel">
            <div className="panel-head">
              <div>
                <div className="eyebrow">Step 3</div>
                <h2>Invite teammates</h2>
              </div>
            </div>
            <form className="settings-form" onSubmit={handleInvite}>
              <label>
                Email
                <input type="email" value={inviteEmail} onChange={(event) => setInviteEmail(event.target.value)} placeholder="teammate@company.com" required />
              </label>
              <label>
                Role
                <select value={inviteRole} onChange={(event) => setInviteRole(event.target.value)}>
                  {INVITE_ROLES.map((role) => (
                    <option key={role} value={role}>{role}</option>
                  ))}
                </select>
              </label>
              <label>
                Project scope
                <select value={inviteProjectId} onChange={(event) => setInviteProjectId(event.target.value)}>
                  <option value="">Entire organization</option>
                  {projects.map((project) => (
                    <option key={project.project_id} value={project.project_id}>
                      {project.project}
                    </option>
                  ))}
                </select>
              </label>
              <button type="submit" className="btn" disabled={busy === 'invite'}>
                {busy === 'invite' ? 'Sending...' : 'Send invite'}
              </button>
            </form>
          </section>
        </>
      ) : null}

      {projects.length ? (
        <section className="panel settings-panel">
          <div className="panel-head">
            <div>
              <div className="eyebrow">Access</div>
              <h2>Your projects</h2>
            </div>
          </div>
          <div className="access-list">
            {projects.map((project) => (
              <article key={project.tenant_id} className="access-row">
                <div>
                  <strong>{project.organization} / {project.project}</strong>
                  <p>{project.tenant_id}</p>
                </div>
                <span className="role-badge">{project.role}</span>
              </article>
            ))}
          </div>
        </section>
      ) : null}
    </Layout>
  )
}
