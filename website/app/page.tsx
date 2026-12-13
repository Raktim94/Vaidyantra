import Image from 'next/image';
import Journey from '../components/Journey';
import { Footer, Header } from '../components/SiteChrome';
import { repo } from '../lib/legal';

const features = [
  ['01', 'Patient records', 'Find or register a synthetic patient and keep the next step close at hand.'],
  ['02', 'Appointments', 'Choose a service and available time, with capacity and patient conflicts checked.'],
  ['03', 'Arrivals & queue', 'Check in, see the queue, and record an administrative handoff as the day moves along.'],
  ['04', 'Staff workspace', 'Use role-aware views for follow-up, shared tasks, cancellation reviews and inventory.'],
  ['05', 'Advisory intake', 'Get rule-backed suggestions for service and urgency. They are advisory, not a diagnosis.'],
  ['06', 'Language & access', 'Use English and Bengali on core reception screens; additional coverage and review are in progress.'],
];
const faqs = [
  ['Is Vaidyantra ready for real patients?', 'No. This is a synthetic, single-facility prototype. Do not enter real patient information or use it for clinical care.'],
  ['Can I try it?', 'Yes, on your own machine. The repository documents a Docker image and a from-source setup, both with synthetic data. There is no verified public deployment, so this website is an introduction rather than the application.'],
  ['Does the intake assistant make clinical decisions?', 'No. It provides advisory suggestions. Deterministic safety rules run even without an AI provider, and a live model-backed request has not been verified.'],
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
              <a className="btn amber wide" href={`${repo}/blob/main/TUTORIAL.md`}>Follow the tutorial</a>
              <a className="btn dim" href="#journey">See how it works</a>
              <a className="btn dim" href={`${repo}/blob/main/docs/README.md`}>Read the docs</a>
              <a className="btn dim" href={repo}>GitHub repository</a>
              <a className="btn dim" href={`${repo}/blob/main/ROADMAP.md`}>View the roadmap</a>
            </div>
            <ul className="trust"><li>Open source</li><li>Synthetic data only</li><li>Reception first</li></ul>
            <figure className="window">
              <div className="window-bar"><span className="dots"><i /><i /><i /></span><span className="window-title">Reception workspace</span><span className="window-tag">Synthetic data</span></div>
              <Image src="/reception.png" width={1440} height={1183} alt="Earlier Vaidyantra reception workspace showing a synthetic patient and appointment queue" priority />
              <figcaption>Earlier reception screen. The current app has moved on; the repository shows what is built today.</figcaption>
            </figure>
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
              <div className="status-head"><span>Project status</span><span className="pill">Synthetic data only</span></div>
              <dl>
                <div><dt>Reception journey</dt><dd>Working, sample data</dd></div>
                <div><dt>Real-world validation</dt><dd>Still needed</dd></div>
                <div><dt>Live deployment</dt><dd>Not verified</dd></div>
                <div><dt>Real patient use</dt><dd>Not supported</dd></div>
              </dl>
              <small>Not clinical software. Use synthetic data only.</small>
            </div>
          </div>
        </section>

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
            <p>Explore the prototype, follow the journey with synthetic data, and open an issue or pull request.</p>
          </div>
          <a className="btn solid" href={repo}>Visit Vaidyantra on GitHub</a>
        </section>
      </main>
      <Footer />
    </>
  );
}
