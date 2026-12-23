import Image from 'next/image';
import { author, demo, repo } from '../lib/legal';

export function Header() {
  return (
    <header className="site-header">
      <div className="wrap header-row">
        <a className="brand" href="/" aria-label="Vaidyantra home">
          <Image src="/logo.png" width={36} height={36} alt="" priority />
          <span>Vaidyantra</span>
        </a>
        <nav className="main-nav" aria-label="Main navigation">
          <a href="/">Home</a>
          <a href={demo}>Live demo</a>
          <a href="/#install">Install</a>
          <a href="/#features">Features</a>
          <a href="/#journey">How it works</a>
          <a href={`${repo}/blob/main/docs/README.md`}>Docs</a>
          <a href="/#faq">FAQ</a>
        </nav>
        <div className="header-actions">
          <a className="btn ghost" href={repo}>
            <svg width="18" height="18" viewBox="0 0 24 24" aria-hidden="true" fill="currentColor"><path d="M12 .5a11.5 11.5 0 0 0-3.64 22.41c.58.1.79-.25.79-.56v-2c-3.2.7-3.87-1.37-3.87-1.37-.52-1.33-1.28-1.69-1.28-1.69-1.04-.71.08-.7.08-.7 1.15.08 1.76 1.19 1.76 1.19 1.03 1.76 2.69 1.25 3.35.96.1-.74.4-1.25.73-1.54-2.55-.29-5.24-1.28-5.24-5.69 0-1.26.45-2.28 1.19-3.09-.12-.29-.52-1.46.11-3.05 0 0 .97-.31 3.17 1.18a10.9 10.9 0 0 1 5.78 0c2.2-1.49 3.17-1.18 3.17-1.18.63 1.59.23 2.76.11 3.05.74.81 1.19 1.83 1.19 3.09 0 4.42-2.7 5.4-5.27 5.68.41.36.78 1.06.78 2.14v3.17c0 .31.21.67.8.56A11.5 11.5 0 0 0 12 .5Z"/></svg>
            GitHub
          </a>
          <a className="btn live" href={demo}><span className="live-dot" aria-hidden="true" />Live demo</a>
        </div>
      </div>
    </header>
  );
}

export function Footer() {
  return (
    <footer className="site-footer">
      <div className="wrap footer-grid">
        <div>
          <a className="brand" href="/"><Image src="/logo.png" width={36} height={36} alt="" /><span>Vaidyantra</span></a>
          <p>Open-source hospital operations, starting at reception. An open-source prototype, not approved for clinical care.</p>
        </div>
        <div><h3>Explore</h3><a href={demo}>Live demo</a><a href="/#install">Install</a><a href="/#features">Features</a><a href="/#journey">How it works</a><a href="/#status">Project status</a><a href="/#faq">FAQ</a></div>
        <div><h3>Project</h3><a href={repo}>GitHub</a><a href={`${repo}/blob/main/TUTORIAL.md`}>Tutorial</a><a href={`${repo}/blob/main/ROADMAP.md`}>Roadmap</a><a href={`${repo}/blob/main/LICENSE`}>AGPL-3.0 licence</a><a href={`${repo}/blob/main/docs/README.md`}>Documentation</a></div>
        <div><h3>Legal</h3><a href="/privacy">Privacy</a><a href="/terms">Terms</a><a href="/accessibility">Accessibility</a></div>
      </div>
      <div className="wrap footer-bottom">
        <span>© {new Date().getFullYear()} <a href={author.url} rel="author">{author.name}</a> · Open source under the <a href={`${repo}/blob/main/LICENSE`}>AGPL-3.0</a> · Designed and built by <a href={author.url} rel="author">raktimranjit.com</a></span>
        <nav aria-label="Legal"><a href="/privacy">Privacy</a><a href="/terms">Terms</a><a href="/accessibility">Accessibility</a></nav>
      </div>
    </footer>
  );
}
