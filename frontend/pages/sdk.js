import Layout from '../components/Layout'

const snippets = [
  {
    name: 'Node.js',
    backend: 'Express / Next.js',
    code: `import axios from 'axios';

const codily = axios.create({ baseURL: process.env.CODILY_URL });

await codily.post('/jobs', {
  type: 'email',
  payload: { to: 'team@acme.dev', subject: 'Hello', body: 'Codily is live' },
});`,
  },
  {
    name: 'Go',
    backend: 'Gin / Fiber / net-http',
    code: String.raw`type JobPayload struct {
  Type string \`json:"type"\`
  Payload map[string]any \`json:"payload"\`
}

// POST /jobs using the standard library or your preferred client.
`,
  },
  {
    name: 'Python',
    backend: 'FastAPI / Flask',
    code: `import requests

requests.post(
    f"{RELAY_URL}/jobs",
    json={"type": "data_transform", "payload": {"source": "s3://bucket/file.json"}},
)`,
  },
  {
    name: 'Java',
    backend: 'Spring Boot',
    code: `WebClient.create(RELAY_URL)
  .post()
  .uri("/jobs")
  .bodyValue(Map.of("type", "image_resize", "payload", Map.of("width", 1024)))
  .retrieve()
  .bodyToMono(String.class);`,
  },
]

export default function SdkPage() {
  return (
    <Layout>
      <div className="hero">
        <div className="hero-copy">
          <div className="eyebrow">Codily</div>
          <h1>SDK showcase for multiple backends</h1>
          <p>Copy-friendly examples for common backend stacks so the product feels ready for real integrations.</p>
        </div>
        <div className="hero-stats">
          <strong>4</strong>
          <span>backend examples</span>
        </div>
      </div>

      <section className="sdk-grid">
        {snippets.map((snippet) => (
          <article key={snippet.name} className="panel sdk-panel">
            <div className="panel-head">
              <div>
                <div className="eyebrow">{snippet.backend}</div>
                <h2>{snippet.name}</h2>
              </div>
            </div>
            <pre className="code-block">{snippet.code}</pre>
          </article>
        ))}
      </section>

      <section className="panel" style={{marginTop: 18}}>
        <div className="panel-head">
          <div>
            <div className="eyebrow">Backend map</div>
            <h2>SDK coverage</h2>
          </div>
        </div>
        <div className="coverage-grid">
          <div><strong>Node.js</strong><span>Express, Next.js, NestJS</span></div>
          <div><strong>Go</strong><span>net/http, Gin, Fiber</span></div>
          <div><strong>Python</strong><span>FastAPI, Flask, Django</span></div>
          <div><strong>Java</strong><span>Spring Boot, Micronaut, Quarkus</span></div>
        </div>
      </section>
    </Layout>
  )
}