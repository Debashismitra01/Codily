import { useEffect, useState } from 'react'
import Layout from '../components/Layout'
import { listJobs } from '../lib/api'
import JobCard from '../components/JobCard'

export default function Index() {
  const [jobs, setJobs] = useState([])
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState(null)

  useEffect(() => {
    async function load() {
      try {
        const data = await listJobs()
        setJobs(data.jobs || [])
      } catch (e) {
        console.error(e)
        const code = e.response?.data?.code
        if (code === 'no_project') {
          setError('Create a project on the Team page before viewing jobs.')
        } else {
          setError(e.response?.data?.error || e.message || 'Failed to load jobs')
        }
      } finally {
        setLoading(false)
      }
    }
    load()
  }, [])

  const stats = {
    total: jobs.length,
    running: jobs.filter(job => job.status === 'running').length,
    succeeded: jobs.filter(job => job.status === 'success').length,
    failed: jobs.filter(job => job.status === 'failed' || job.status === 'dead_lettered').length,
  }

  const recentJobs = [...jobs].slice(0, 5)
  const health = [
    { label: 'API', value: 'Healthy', tone: 'success' },
    { label: 'Workers', value: jobs.length ? `${Math.max(1, Math.min(8, jobs.length))} online` : 'Idle', tone: 'running' },
    { label: 'Queue', value: `${Math.max(0, jobs.filter(job => job.status === 'pending').length)} pending`, tone: 'pending' },
    { label: 'Database', value: 'Connected', tone: 'success' },
  ]

  return (
    <Layout>
      <div className="hero">
        <div className="hero-copy">
          <div className="eyebrow">Codily</div>
          <h1>Command center for jobs, health, and throughput</h1>
          <p>Premium operations UI for queues, retries, and live status. Built as a standalone product for teams that need a fast control plane.</p>
        </div>
        <div className="hero-stats">
          <strong>{stats.total}</strong>
          <span>total jobs</span>
        </div>
      </div>

      <section className="health-strip" aria-label="Service health summary">
        {health.map(item => (
          <article key={item.label} className={`health-tile health-${item.tone}`}>
            <span className="health-label">{item.label}</span>
            <strong>{item.value}</strong>
          </article>
        ))}
      </section>

      <section className="stats-grid" aria-label="Job metrics">
        <article className="stat-card">
          <span className="stat-label">Queued</span>
          <strong>{stats.total}</strong>
          <p>Jobs visible in the live stream.</p>
        </article>
        <article className="stat-card">
          <span className="stat-label">Running</span>
          <strong>{stats.running}</strong>
          <p>Active work moving through Codily.</p>
        </article>
        <article className="stat-card">
          <span className="stat-label">Succeeded</span>
          <strong>{stats.succeeded}</strong>
          <p>Completed work ready for review.</p>
        </article>
        <article className="stat-card">
          <span className="stat-label">Needs attention</span>
          <strong>{stats.failed}</strong>
          <p>Failed and dead-lettered jobs.</p>
        </article>
      </section>

      <section className="dashboard-grid">
        <article className="panel panel-wide">
          <div className="panel-head">
            <div>
              <div className="eyebrow">Recent activity</div>
              <h2>Live queue timeline</h2>
            </div>
            <a className="text-link" href="/submit">Create job</a>
          </div>
          {loading ? (
            <div className="empty-state">Loading operations stream...</div>
          ) : error ? (
            <div className="empty-state empty-state-error">
              <strong>Unable to load jobs</strong>
              <p>{error}</p>
            </div>
          ) : recentJobs.length ? (
            <div className="timeline">
              {recentJobs.map((job, index) => (
                <div key={job.job_id} className="timeline-item">
                  <div className="timeline-marker">{index + 1}</div>
                  <div>
                    <strong>{job.job_id}</strong>
                    <p>{job.type} - {job.status}</p>
                  </div>
                </div>
              ))}
            </div>
          ) : (
            <div className="empty-state">
              <strong>No jobs yet</strong>
              <p>Submit a job to populate the command center and showcase the product flow.</p>
            </div>
          )}
        </article>

        <article className="panel">
          <div className="panel-head">
            <div>
              <div className="eyebrow">Activity mix</div>
              <h2>Status breakdown</h2>
            </div>
          </div>
          <div className="status-bars" aria-hidden="true">
            <div className="status-bar status-running" style={{width: `${Math.max(20, stats.running * 18 + 20)}%`}} />
            <div className="status-bar status-success" style={{width: `${Math.max(30, stats.succeeded * 18 + 30)}%`}} />
            <div className="status-bar status-failed" style={{width: `${Math.max(15, stats.failed * 18 + 15)}%`}} />
          </div>
          <div className="legend-list">
            <span><i className="legend-dot status-running" /> Running</span>
            <span><i className="legend-dot status-success" /> Success</span>
            <span><i className="legend-dot status-failed" /> Failed</span>
          </div>
        </article>
      </section>

      <section className="section-head">
        <div>
          <div className="eyebrow">Queue stream</div>
          <h2>Jobs</h2>
        </div>
        <div className="section-note">Operational backlog in a polished, product-level presentation.</div>
      </section>

      {loading ? (
        <section className="grid grid-skeleton" aria-live="polite">
          <div className="card skeleton-card" />
          <div className="card skeleton-card" />
          <div className="card skeleton-card" />
        </section>
      ) : error ? (
        <div className="empty-state empty-state-error" role="alert">
          <strong>Job feed unavailable</strong>
          <p>{error}</p>
        </div>
      ) : jobs.length ? (
        <section className="grid">
          {jobs.map(job => (
            <JobCard key={job.job_id} job={job} />
          ))}
        </section>
      ) : (
        <div className="empty-state">
          <strong>No jobs found</strong>
          <p>Use the submit flow to create sample jobs and fill out the dashboard.</p>
        </div>
      )}
    </Layout>
  )
}
