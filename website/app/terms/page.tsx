import type { Metadata } from 'next';
import LegalLayout from '../../components/LegalLayout';
import { legal, repo } from '../../lib/legal';

export const metadata: Metadata = { title: 'Terms | Vaidyantra', description: 'Terms for using this website and the project materials.' };

export default function Terms() {
  return (
    <LegalLayout title="Terms" updated={legal.effectiveDate}>
      <p>By using this website you agree to these terms.</p>
      <h2>Not clinical software</h2>
      <p>Vaidyantra is a prototype that works with synthetic data for a single facility. It is not medical advice, not a medical device, and must not be used for diagnosis, treatment or the care of real patients. Its intake suggestions are advisory only.</p>
      <h2>Information on this site</h2>
      <p>The site describes the project as it stands and its limits. Statements about progress may change as the project changes. The repository is the source of truth for what is implemented and verified.</p>
      <h2>Source code and licence</h2>
      <p>The software is published in the <a href={repo}>repository</a> under the terms stated there. Those terms, not this page, govern use of the code.</p>
      <h2>No warranty</h2>
      <p>This website and the project are provided as is, without warranties of any kind, to the extent the law allows.</p>
    </LegalLayout>
  );
}
