import type { Metadata } from 'next';
import { Geist, Geist_Mono } from 'next/font/google';
import './style.css';

const geist = Geist({ subsets: ['latin'], variable: '--font-vt', display: 'swap' });
const geistMono = Geist_Mono({ subsets: ['latin'], variable: '--font-vt-mono', display: 'swap' });

const description = 'Vaidyantra is an open-source hospital management prototype starting with a clearer outpatient reception journey. Explore the features, the reception journey and the project documentation.';
const url = process.env.NEXT_PUBLIC_SITE_URL;
export const metadata: Metadata = {
  ...(url ? { metadataBase: new URL(url), alternates: { canonical: '/' } } : {}),
  title: 'Vaidyantra | Open-source outpatient reception software', description,
  openGraph: { title: 'Vaidyantra | A clearer start to care', description, type: 'website', ...(url ? { images: ['/reception.png'] } : {}) },
  twitter: { card: 'summary_large_image', title: 'Vaidyantra | A clearer start to care', description, ...(url ? { images: ['/reception.png'] } : {}) },
  icons: { icon: '/logo.png', apple: '/logo.png' },
};
export default function Layout({ children }: { children: React.ReactNode }) {
  return <html lang="en" className={`${geist.variable} ${geistMono.variable}`}><body>{children}</body></html>;
}
