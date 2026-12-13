import type { Metadata } from 'next';
import LegalLayout from '../../components/LegalLayout';
import { legal, repo } from '../../lib/legal';

export const metadata: Metadata = { title: 'Accessibility | Vaidyantra', description: 'Our accessibility approach and known limits.' };

export default function Accessibility() {
  return (
    <LegalLayout title="Accessibility" updated={legal.effectiveDate}>
      <p>We aim for this website to meet WCAG 2.1 level AA. It uses semantic headings and landmarks, visible keyboard focus, text alternatives for meaningful images, and a layout that adapts to small screens.</p>
      <h2>Known limits</h2>
      <p>The site has not had a formal accessibility audit or testing with assistive technology. Some decorative symbols are hidden from screen readers, and some project documents on GitHub are long.</p>
      <h2>Tell us about a barrier</h2>
      <p>If something is hard to use, please open an issue in the <a href={`${repo}/issues`}>repository</a> and describe the page and the problem.</p>
    </LegalLayout>
  );
}
