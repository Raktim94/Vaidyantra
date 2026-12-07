# Vaidyantra project instructions

Vaidyantra is the hospital management software project. Use the [hospital project requirements](requirements/PROJECT_REQUIREMENTS.md) as the starting brief. The current implementation starts with outpatient reception. Record implementation, verification, and limitations in the hospital hackathon evidence pack. Keep all demo and test data synthetic.

Use Next.js and TypeScript for the browser client, Go for application workflows, and PostgreSQL for authoritative records. Add Rust components when a backend workload calls for them. Keep appointment capacity and status changes enforced by the server and the database.

Run the check script against a fresh PostgreSQL database on the LOQ before pushing changes. Use the GitHub Actions workflow to verify the pushed commit. Update the README as functionality and setup change.
