import Layout from '../components/Layout'

export default function PrivacyPage() {
  return (
    <Layout>
      <div className="hero" style={{marginBottom:16}}>
        <div className="hero-copy">
          <div className="eyebrow">Legal</div>
          <h1>Privacy policy</h1>
          <p>This is a placeholder privacy page for the Codily showcase. Replace it with your production policy before launch.</p>
        </div>
      </div>

      <section className="panel prose-panel">
        <h2>What this page covers</h2>
        <p>Use this page to explain what data the platform processes, how job payloads are handled, retention limits, and how users can request deletion or support.</p>
        <p>For the current roadmap, this is intentionally lightweight and documentation-first.</p>
      </section>
    </Layout>
  )
}