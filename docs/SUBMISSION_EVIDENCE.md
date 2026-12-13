# Submission pass evidence

Status: a synthetic demo. Not clinically validated, not a production system, and not a record of clinical use.

## Code under test

- Branch: `feature/submission-pass`
- Code commit tested: `f0aede2` (scripts, catalogue results layout, README). A later commit on this branch adds only the evidence documents.
- Working tree was clean when `check.sh` ran.

## Commands run

Environment: Go 1.26.8, Node 26.13.1, PostgreSQL 18.6 (fresh database per run). The owner's rule is to run on the LOQ runner. This batch ran on a local Linux workstation instead; the hosted CI check on the PR head is the second environment.

```bash
DATABASE_URL=<fresh db> bash scripts/check.sh          # exit 0
DATABASE_URL=<demo db>  bash scripts/backup.sh          # exit 0
DATABASE_URL=<admin>    bash scripts/restore-check.sh   # exit 0, 'restore check passed'
```

Negative tests of the restore check (tampered dump, changed recorded count): both exit 1. Details are in [RESTORE_EVIDENCE.md](RESTORE_EVIDENCE.md).

## check.sh results (commit f0aede2)

- Go: `go vet` clean, `go test -race -count=1 ./...`: `ok hospital/frontdesk` (2.51 s).
- Frontend: `next build` and TypeScript check succeeded.
- Front-desk browser checks (`e2e/front-desk.mjs`): 30 of 30 passed.
- Staff workspace browser checks (`e2e/staff-workspace.mjs`): 20 of 20 passed.
- Exit 0.

## Other checks in this batch

- Catalogue results at 375 px: the page does not scroll sideways; each row shows labelled cells, and the Reason text is readable (screenshot checked, then the fixed mobile nav was scrolled past to confirm the Reason line). At 600 px the page does not overflow either.
- Visit note and catalogue import permissions were read in the code and in the existing tests: reception gets 403 on the visit-note endpoints and on catalogue import. The import error text passed to the UI comes from server validation messages only. No handler logs request bodies. Database errors are logged by SQLSTATE only.

## Not yet done

- Real staff identity (OIDC). Demo sign-in does not verify anyone.
- HL7, FHIR and DICOM. Only one CSV catalogue profile exists.
- Deployment. Nothing was deployed by this batch.
- A live Amazon Bedrock call. Not observed.
- Native Bengali review. The owner has paused Bengali work, so no new Bengali text was added and none was reviewed.
- Attachment backup. No attachment store exists.
- Scheduled backups, off-site copy, and any RPO or RTO target.
- Hosted CI result for the PR head: recorded in the pull request, not here.

## Wording

This is a synthetic demo. It is not clinically validated. It is not described as production ready or HIPAA compliant.
