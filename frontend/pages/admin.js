import Layout from '../components/Layout'
import { getActiveTenantId } from '../lib/tenant'

const opsCards = [
  { label: 'Access model', value: 'DB roles', note: 'owner, admin, operator, viewer from memberships' },
  { label: 'Onboarding', value: 'OAuth + org', note: 'login, create project, invite teammates' },
  { label: 'Support role', value: 'owner/admin', note: 'viewer is read-only' },
  { label: 'Routing', value: 'Session backed', note: 'tenant and role come from project membership' },
]

export default function AdminPage() {
  return (
    <Layout>
      <div className="hero">
        <div className="hero-copy">
          <div className="eyebrow">Operator console</div>
          <h1>Multitenant control plane</h1>
          <p>Platform view for shared hosting, tenant operations, and support workflows.</p>
        </div>
        <div className="hero-stats">
          <strong>{getActiveTenantId()}</strong>
          <span>current tenant</span>
        </div>
      </div>

      <section className="stats-grid admin-grid">
        {opsCards.map((card) => (
          <article key={card.label} className="stat-card">
            <span className="stat-label">{card.label}</span>
            <strong>{card.value}</strong>
            <p>{card.note}</p>
          </article>
        ))}
      </section>

      <section className="dashboard-grid">
        <article className="panel panel-wide">
          <div className="panel-head">
            <div>
              <div className="eyebrow">Provisioning</div>
              <h2>Tenant onboarding checklist</h2>
            </div>
          </div>
          <div className="timeline">
            <div className="timeline-item"><div className="timeline-marker">1</div><div><strong>Create org</strong><p>Assign the initial tenant id and owner role.</p></div></div>
            <div className="timeline-item"><div className="timeline-marker">2</div><div><strong>Invite users</strong><p>Add admins, operators, and viewers to the tenant.</p></div></div>
            <div className="timeline-item"><div className="timeline-marker">3</div><div><strong>Seed jobs</strong><p>Preload demo queues so the dashboard feels alive.</p></div></div>
          </div>
        </article>

        <article className="panel">
          <div className="panel-head">
            <div>
              <div className="eyebrow">Policy</div>
              <h2>Access rules</h2>
            </div>
          </div>
          <ul className="policy-list">
            <li>Viewers can inspect jobs but cannot submit or requeue them.</li>
            <li>Operators can submit and retry work in their tenant only.</li>
            <li>Admins can manage tenant settings and support workflows.</li>
          </ul>
        </article>
      </section>
    </Layout>
  )
}
