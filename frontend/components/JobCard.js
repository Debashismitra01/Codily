import Link from 'next/link'

export default function JobCard({ job }) {
  const status = job.status || 'unknown'
  const statusClass = `badge badge-${status}`
  const typeLabel = job.type || 'unknown'
  return (
    <article className="card">
      <div className="card-head">
        <h3><Link href={`/jobs/${job.job_id}`}>{job.job_id}</Link></h3>
        <span className={statusClass}>{status}</span>
      </div>
      <div className="card-body">
        <div className="card-meta-row">
          <span className="card-meta-label">Type</span>
          <span>{typeLabel}</span>
        </div>
        <div className="card-meta-row">
          <span className="card-meta-label">Created</span>
          <span>{job.created_at || 'just now'}</span>
        </div>
      </div>
    </article>
  )
}
