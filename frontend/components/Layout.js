import Header from './Header'

export default function Layout({ children }) {
  return (
    <div className="app-root">
      <Header />
      <main className="container">
        {children}
      </main>
      <footer className="site-footer">MIT (c) Codily - Run. Observe. Scale.</footer>
    </div>
  )
}
