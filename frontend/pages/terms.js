import Layout from '../components/Layout'

export default function TermsPage() {
  return (
    <Layout>
      <div className="hero" style={{marginBottom:16}}>
        <div className="hero-copy">
          <div className="eyebrow">Legal</div>
          <h1>Terms of service</h1>
          <p>This is a placeholder terms page for the Codily showcase. Replace it with your launch-ready terms before distribution.</p>
        </div>
      </div>

      <section className="panel prose-panel">
        <h2>What this page covers</h2>
        <p>Use this page to document permitted use, uptime expectations, support boundaries, liability, and how users should evaluate the service in demos or production pilots.</p>
        <p>For now it exists so the productization roadmap has a real destination for the legal surface.</p>
      </section>
    </Layout>
  )
}