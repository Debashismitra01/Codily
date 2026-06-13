import { useRouter } from 'next/router'
import { useEffect, useState } from 'react'
import Layout from '../../components/Layout'
import { getJob, requeueJob } from '../../lib/api'

export default function JobPage() {
  const router = useRouter()
  const { id } = router.query
  const [job, setJob] = useState(null)
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState(null)
  const [msg, setMsg] = useState(null)
  const [requeueing, setRequeueing] = useState(false)

  useEffect(() => {
    if (!id) return
    async function load() {
      try {
        const res = await getJob(id)
        setJob(res)
      } catch (e) {
        console.error(e)
        setError(e.message || 'Failed to load job')
      } finally {
        setLoading(false)
      }
    }
    load()
  }, [id])

  async function onRequeue() {
    setRequeueing(true)
    try {
      const res = await requeueJob(id)
      setMsg('Requeued')
      setJob(res)
    } catch (e) {
      setMsg('Error: ' + e.message)
    } finally {
      setRequeueing(false)
    }
  }

  return (
    <Layout>
      {loading ? (
        <div className="empty-state">Loading job details...</div>
      ) : error ? (
        <div className="empty-state empty-state-error" role="alert">
          <strong>Unable to load job</strong>
          <p>{error}</p>
        </div>
      ) : job ? (
        <div style={{maxWidth:900}}>
          <div className="hero" style={{marginBottom:16}}>
            <div className="hero-copy">
              <div className="eyebrow">Job detail</div>
              <h1>{job.job_id}</h1>
              <p>{job.type} · {job.status} · {job.created_at}</p>
            </div>
            <div className="hero-stats">
              <strong>{job.status}</strong>
              <span>current state</span>
            </div>
          </div>

          <div className="dashboard-grid">
            <article className="panel panel-wide">
              <div className="panel-head">
                <div>
                  <div className="eyebrow">Payload</div>
                  <h2>Job data</h2>
                </div>
              </div>
              <pre className="code-block">{JSON.stringify(job, null, 2)}</pre>
            </article>

            <article className="panel">
              <div className="panel-head">
                <div>
                  <div className="eyebrow">Actions</div>
                  <h2>Job controls</h2>
                </div>
              </div>
              <div className="detail-actions">
                <button onClick={onRequeue} disabled={requeueing}>{requeueing ? 'Requeueing...' : 'Requeue job'}</button>
                {msg && <div className="detail-message">{msg}</div>}
              </div>
            </article>
          </div>
        </div>
      ) : (
        <div className="empty-state">
          <strong>Job not found</strong>
          <p>The requested job does not exist in the Codily feed.</p>
        </div>
      )}
    </Layout>
  )
}
