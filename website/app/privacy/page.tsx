import type { Metadata } from 'next';
import LegalLayout from '../../components/LegalLayout';
import { legal, repo } from '../../lib/legal';

export const metadata: Metadata = { title: 'Privacy | Vaidyantra', description: 'What this website does and does not collect.' };

export default function Privacy() {
  return (
    <LegalLayout title="Privacy" updated={legal.effectiveDate}>
      <p>This website introduces the Vaidyantra open-source project. It has no forms, accounts, comments or tracking scripts, and it does not set cookies of its own.</p>
      <h2>What we collect</h2>
      <p>The website does not ask for, store or process personal information. Like any web server, the host may keep standard technical logs (such as IP address and requested page) for security and reliability.</p>
      <h2>Patient information</h2>
      <p>Do not enter real patient information into Vaidyantra. The software is a prototype and is not approved for clinical or real patient use.</p>
      <h2>Images and sample data</h2>
      <p>Every screenshot and image on this website, and in the project's documentation, was generated with synthetic data. No image shows a real patient, appointment or record.</p>
      <h2>Links to other sites</h2>
      <p>This site links to the project's <a href={repo}>GitHub repository</a>. GitHub has its own privacy practices.</p>
      <h2>Questions</h2>
      <p>Open an issue in the <a href={`${repo}/issues`}>repository</a> with any privacy question.</p>
    </LegalLayout>
  );
}
