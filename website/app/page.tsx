import ScreenshotGallery from '../components/ScreenshotGallery';
import Image from 'next/image';
import Journey from '../components/Journey';
import { Footer, Header } from '../components/SiteChrome';
import CopyCommand from '../components/CopyCommand';
import { demo, installCommand, repo } from '../lib/legal';

const features = [
  ['01', 'Patient records', 'Find or register a patient by name, chart code or phone. A possible existing chart stops duplicate registration.'],
  ['02', 'Appointments', 'Choose a service and available time, with capacity and patient conflicts checked.'],
  ['03', 'Arrivals & queue', 'Check in, see the queue, and record an administrative handoff as the day moves along. Print a queue ticket without patient details.'],
  ['04', 'Staff workspace', 'An Overview dashboard (21-day trend, service mix, wait time, team by role), role-aware views for follow-up, tasks, cancellation reviews, inventory and catalogue import, plus a doctor view with signed visit notes for handed-off visits.'],
  ['05', 'Advisory intake', 'Get rule-backed suggestions for service and urgency. They are advisory, not a diagnosis.'],
  ['06', 'Language & access', 'Use English and Bengali on core reception screens, in light or dark theme; additional coverage and review are in progress.'],
];
const faqs = [
  ['Is Vaidyantra ready for real patients?', 'No. This is a single-facility prototype and is not approved for clinical use.'],
  ['Can I try it?', 'Yes, right now. The live demo opens straight into the staff workspace with synthetic data and no password, and it resets every three hours. You can also install your own copy with one command.'],
  ['Does the intake assistant make clinical decisions?', 'No. It provides advisory suggestions. Deterministic safety rules run even without an AI provider, and a live model-backed request has not been verified.'],
  ['How do I install it?', 'Run the one-command installer from the repository (needs Docker with Compose). It starts the app and PostgreSQL and prints a one-time setup token; the first visit creates your administrator, who then adds staff with their own passwords. No demo data is created. The installer is run in CI on a clean Linux machine on every change to it; it has not been tested on other systems.'],
  ['Can I contribute?', 'Yes. Explore the repository, documentation, and roadmap to see what is implemented and where help is needed.'],
];

export default function Home() {
  return (
    <>
      <Header />
      <main id="top">
        <section className="hero">
          <div className="wrap hero-inner">
            <div className="logo-tile"><Image src="/logo.png" width={72} height={72} alt="Vaidyantra logo" priority /></div>
            <h1>Open-source outpatient reception software.</h1>
            <p className="lede">Vaidyantra explores a simpler, more connected front desk: find a patient, book a time, welcome the arrival and record the handoff, all in one place.</p>
            <div className="cta-grid">
              <a className="btn amber wide" href={demo}><span className="live-dot dark" aria-hidden="true" />Try the live demo</a>
              <a className="btn dim wide2" href="#install">Install in one command</a>
              <a className="btn dim wide2" href={`${repo}/blob/main/TUTORIAL.md`}>Follow the tutorial</a>
                            <a className="btn dim wide2" href={`${repo}/blob/main/docs/README.md`}>Read the docs</a>
              <a className="btn dim wide2" href={repo}>GitHub repository</a>
            </div>
            <ul className="trust"><li>Open source</li><li>Self-hosted</li><li>Per-person staff accounts</li><li>Reception first</li></ul>
            <figure className="window">
              <div className="window-bar"><span className="dots"><i /><i /><i /></span><span className="window-title">Reception workspace</span><span className="window-tag">Preview</span></div>
              <Image src="/reception.png" width={1440} height={1183} alt="Earlier Vaidyantra reception workspace showing a patient and appointment queue" priority />
              <figcaption>Earlier reception screen, shown with synthetic data. The current app has moved on; the repository shows what is built today.</figcaption>
            </figure>
          </div>
        </section>

        <section className="section" id="install">
          <div className="wrap install-grid">
            <div>
              <p className="mono-label dotted">Install</p>
              <h2>One command. Your own hospital front desk.</h2>
              <p className="sub">Needs Docker with Compose. The installer starts the app and PostgreSQL, waits until they are healthy and prints the address and a one-time setup token. Paste the token, create your administrator, then add staff from the Team tab.</p>
              <CopyCommand command={installCommand} />
              <ol className="steps">
                <li>Run the command on any Linux, macOS or WSL2 machine with Docker.</li>
                <li>Open <code>http://localhost:18080</code> and paste the setup token.</li>
                <li>Create your administrator and add your team. No sample data is created.</li>
              </ol>
              <div className="row-btns">
                <a className="btn solid" href={demo}>Or try it live first</a>
                <a className="btn ghost" href={`${repo}#quick-start`}>Other ways to install</a>
              </div>
            </div>
            <img className="install-anim" src="/install-animated.svg" alt="Terminal animation: run the one-line installer, open the address, paste the setup token" width={1000} height={344} loading="lazy" />
          </div>
        </section>

        <section className="section tint" id="journey">
          <div className="wrap">
            <p className="mono-label dotted">How it works</p>
            <h2>One journey, from arrival to handoff.</h2>
            <Journey />
            <a className="text-link" href={`${repo}/blob/main/TUTORIAL.md`}>Follow the journey in the tutorial</a>
          </div>
        </section>

        <section className="section" id="features">
          <div className="wrap">
            <p className="mono-label dotted">What&apos;s inside</p>
            <h2>Everything a small front desk reaches for.</h2>
            <p className="sub">Designed around the rhythm of outpatient reception, with a foundation for broader hospital workflows.</p>
            <div className="feature-grid">
              {features.map(([n, t, b]) => (
                <article className="card" key={n}><span className="mono-label">{n} / 06</span><h3>{t}</h3><p>{b}</p></article>
              ))}
            </div>
            <a className="text-link" href={`${repo}#readme`}>Explore current capabilities</a>
          </div>
        </section>

        <section className="band" id="status">
          <div className="wrap band-grid">
            <div>
              <p className="mono-label dotted light">Building in the open</p>
              <h2>Open by design. Honest about progress.</h2>
              <p>Vaidyantra is a work in progress. The repository shares the code, research, decisions, tests and roadmap so you can see what has been built and what still needs work.</p>
              <div className="row-btns">
                <a className="btn mint" href={repo}>Explore the repository</a>
                <a className="btn dim" href={`${repo}/blob/main/ROADMAP.md`}>View the roadmap</a>
              </div>
            </div>
            <div className="status-card">
              <div className="status-head"><span>Project status</span><span className="pill">Prototype</span></div>
              <dl>
                <div><dt>Reception journey</dt><dd>Working</dd></div>
                <div><dt>First-run setup and staff accounts</dt><dd>Built, password sign-in</dd></div>
                <div><dt>Real-world validation</dt><dd>Still needed</dd></div>
                <div><dt>Public synthetic demo</dt><dd>Live, resets every 3 hours</dd></div>
                <div><dt>One-command install</dt><dd>Verified in CI on clean Linux</dd></div>
                <div><dt>Doctor visit note</dt><dd>Demo, signed and immutable</dd></div>
                <div><dt>Backup and restore</dt><dd>Checked on a scratch database</dd></div>
                <div><dt>Real patient use</dt><dd>Not supported</dd></div>
              </dl>
              <small>Not clinical software.</small>
            </div>
          </div>
        </section>

        <ScreenshotGallery />

        <section className="section" id="faq">
          <div className="wrap narrow">
            <h2 className="center">Common questions</h2>
            <div className="faq-list">
              {faqs.map(([q, a]) => (
                <details key={q}><summary>{q}<span aria-hidden="true">+</span></summary><p>{a}</p></details>
              ))}
            </div>
            <p className="center sub"><a className="text-link" href={`${repo}/blob/main/docs/README.md`}>Read the full documentation</a></p>
          </div>
        </section>

        <section className="wrap final-cta">
          <div>
            <h2>Help shape a more connected front desk.</h2>
            <p>Explore the prototype, follow the journey, and open an issue or pull request.</p>
          </div>
          <a className="btn solid" href={repo}>Visit Vaidyantra on GitHub</a>
        </section>
      </main>
      <Footer />
    </>
  );
}
