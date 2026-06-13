import { useState } from 'react'
import Layout from '../components/Layout'
import { submitJob } from '../lib/api'

export default function Submit() {
  const [type, setType] = useState('email')
  const [payload, setPayload] = useState('{"to":"alice@example.com","subject":"Hi","body":"Hello"}')
  const [result, setResult] = useState(null)
  const [submitting, setSubmitting] = useState(false)

  async function onSubmit(e) {
    e.preventDefault()
    setSubmitting(true)
    try {
      const parsed = JSON.parse(payload)
      const res = await submitJob({ type, payload: parsed })
      setResult(res)
    } catch (err) {
      setResult({ error: err.message })
    } finally {
      setSubmitting(false)
    }
  }

  return (
    <Layout>
      <div className="hero" style={{marginBottom:16}}>
        <div className="hero-copy">
          <div className="eyebrow">Codily</div>
          <h1>Submit job</h1>
          <p>Create a new Codily job with a polished, production-grade form treatment.</p>
        </div>
        <div className="hero-stats">
          <strong>3</strong>
          <span>sample job types</span>
        </div>
      </div>

      <form onSubmit={onSubmit} className="panel form-panel" style={{maxWidth:720}}>
        <label>Type
          <select value={type} onChange={e => setType(e.target.value)} aria-label="Job type">
            <option value="email">email</option>
            <option value="image_resize">image_resize</option>
            <option value="data_transform">data_transform</option>
          </select>
        </label>

        <label>Payload (JSON)
          <textarea rows={12} value={payload} onChange={e => setPayload(e.target.value)} aria-label="Job payload" />
        </label>

        <div className="form-actions">
          <button type="submit" disabled={submitting}>{submitting ? 'Submitting...' : 'Submit job'}</button>
          <span className="form-hint">Payloads are validated by the API before enqueueing.</span>
        </div>
      </form>

      {result && (
        <div className="panel result-panel" style={{marginTop:16}}>
          <div className="panel-head">
            <div>
              <div className="eyebrow">Submission result</div>
              <h2>API response</h2>
            </div>
          </div>
          <pre className="code-block">{JSON.stringify(result, null, 2)}</pre>
        </div>
      )}
    </Layout>
  )
}
