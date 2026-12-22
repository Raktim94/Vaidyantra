# Windows MSIX verification (23 December 2026)

Package: `Vaidyantra-1.0.7.0` (x64). Built on the spare Windows 11 Home laptop itself (build 26300; Go 1.27.5, Node 24, .NET 8.0.428, Windows SDK build tools 10.0.28000, PostgreSQL 18.7.0 pinned by SHA-256). Synthetic data only.

## What was run and the result

| Check | Result |
|---|---|
| `makeappx pack` sideload + Store packages | OK (about 122 MB each) |
| `validate-msix.ps1` (manifest, assets, payload, no secret-like files) | OK |
| Self-signed sideload package signs; Store package unsigned | OK |
| Fresh install for a desktop user, launch from the app list entry | Server healthy 17 s after install (includes one-time database creation) |
| First run | Opens on setup step 3 of 6 ("Hospital or clinic name"); no token dialog, nothing to type |
| Complete first-time setup through the API | OK; facility name persisted |
| Close the window | Server and database exit in 0.5-1.6 s; no `postmaster.pid` left |
| Reopen | Healthy in 2.5-3.1 s; data persisted |
| Force-kill everything, then reopen | Healthy in 2.5 s, data intact (3 of 3 runs after setup) |
| Start a second copy while running | No second process (single instance) |
| Update 1.0.6.0 -> 1.0.7.0 installed over the old one (app closed first) | Data kept; database runtime refreshed; healthy in 9 s |
| Memory with everything running | about 1.1 GB total including WebView2 |

## Bugs found on the real machine and fixed

1. `initdb` cannot start `postgres.exe` from the protected `WindowsApps` folder ("Access is denied"). The launcher now copies the runtime to the user data folder with a version marker, retries, and re-copies after an update.
2. The launcher hung at "Starting the database": `pg_ctl start` leaves the database running, which kept the launcher's output pipes open. The database is now started with no inherited pipes and its output goes to a log file.
3. Folders are created by a child process so the launcher and its children see the same path (the OrderRestro 1.0.19 AppData lesson).
4. `New-SelfSignedCertificate` and `signtool` fail in an SSH session; the certificate is now generated in memory, and signing ran in the desktop session.

## Not verified

- Microsoft Store submission and certification. The Store package uses a placeholder identity (`NodeDR.Vaidyantra`, `CN=NodeDR Vaidyantra Test`). It must be rebuilt with the identity values from Partner Center (see `windows/msix/STORE-LISTING.md`).
- Windows App Certification Kit (needs the full Windows SDK installer, not available without admin here).
- Windows 10, ARM64, low-memory machines, and a machine without the WebView2 runtime (the launcher shows an install message; untested).
- Uninstall: app files are removed, but the data folder `%LOCALAPPDATA%\Vaidyantra` (database, runtime copy, logs) is kept by design so patient data is not destroyed.
- The GitHub Actions workflow `vaidyantra-msix.yml` (CI path); the laptop build is the verified path.
- The app itself is pre-pilot software. `main` also carries merged Codex work with 4 known failing Go tests.
