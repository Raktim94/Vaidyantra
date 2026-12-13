import Link from 'next/link';
import { Footer, Header } from './SiteChrome';

export default function LegalLayout({ title, updated, children }: { title: string; updated: string; children: React.ReactNode }) {
  return (
    <>
      <Header />
      <main className="legal wrap" id="top">
        <Link className="text-link" href="/">← Back to Vaidyantra</Link>
        <h1>{title}</h1>
        <p className="fine">Effective {updated}</p>
        {children}
      </main>
      <Footer />
    </>
  );
}
