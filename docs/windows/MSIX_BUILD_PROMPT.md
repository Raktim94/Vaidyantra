# Prompt: build and verify the Vaidyantra Windows MSIX for Microsoft Store submission

Use this prompt for the coding agent. Reference implementation: the OrderRestro Windows package (`Raktim94/orderrestro`, folder `windows/msix`, workflow `.github/workflows/windows-msix.yml`). Read it first and copy its structure and the lessons below. Synthetic data only.

## Goal

Produce `Vaidyantra-<version>.msix` (x64, Windows 10 1809+ / Windows 11) that installs on a clean Windows machine, starts the whole Vaidyantra stack locally with no Docker, and shows the staff workspace in a native window. It must be ready to upload to Microsoft Partner Center (the Store re-signs it) and must also have a sideload variant signed with a self-signed test certificate plus an install script.

## Architecture to implement (mirror OrderRestro)

1. **Payload**: the Go API built for `windows/amd64` (`CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath`), the static web export `web/out` (served via `FRONT_DESK_WEB_DIR`), and a bundled PostgreSQL 18 Windows x64 binary set (portable zip, license files included). Pin versions and verify SHA-256 of every downloaded archive in the build script.
2. **Launcher**: a .NET 8 WinForms or WinUI host with WebView2 (Evergreen runtime check; show a clear message and the installer link if missing). It: creates data/log/upload folders, runs `initdb` once, starts Postgres on a free localhost port, starts the Go server bound to 127.0.0.1 on a free port, waits for a real readiness check (`/healthz`, then the sign-in page), then navigates the WebView to it. On exit it stops the server and Postgres cleanly (`pg_ctl stop -m fast`). Single instance only. Show progress ("Starting the database...", "Starting the server...") and an error screen with a "Copy diagnostics" button and the log folder path.
3. **First run**: use the existing real-install flow (setup token, first facility admin). Do not enable `FRONT_DESK_DEMO`. Show the setup token path in the first-run screen.
4. **Data location**: user data under `%LOCALAPPDATA%\Vaidyantra`. IMPORTANT (OrderRestro bug 1.0.19): inside an MSIX, the launcher's own writes to `%LOCALAPPDATA%` are redirected to `Packages\<PFN>\LocalCache`, but child processes (initdb, pg_ctl, the server) see the real path. Create every data, log and upload folder through a child process (`cmd /c mkdir`), never `Directory.CreateDirectory` in the launcher, and verify from a child process that the folder exists.
5. **Robustness lessons from OrderRestro/Rechvix**: write marker files (`.copy-complete`, `initdb.ok`) so a half-copied runtime or half-initialised database is detected and repaired on next start; retry the runtime copy up to 6 times (antivirus locks DLLs; robocopy exit code 9); delete stale runtime/pid files at start; do not hash the whole runtime on every start (size check only; full hash only in a Repair script); keep Postgres `max_connections=40`, `shared_buffers=64MB`.
6. **Security**: loopback binding only, random per-install database password stored with DPAPI, no telemetry, no network calls at start. No secrets in the package. Logs must never contain patient fields.

## Packaging

- `windows/msix/AppxManifest.xml`: identity name/publisher placeholders that Partner Center reserves (read them from a single build parameter), `runFullTrust` capability only, `ProcessorArchitecture=x64`, `MinVersion=10.0.17763.0`, proper `VisualElements` (display name "Vaidyantra", description, background colour), start-menu tile.
- Visual assets: generate all required sizes (44, 71, 150, 310 square, 310x150 wide, 50 store logo, splash 620x300, plus scale-100/125/150/200/400 variants and target-size/altform-unplated icons) from one source mark. No trademarked or lookalike logos.
- `windows/msix/build-windows-msix.ps1`: parameters `-Version 1.0.N.0` (4-part), `-Publisher`, `-Identity`, `-Store` (unsigned for Partner Center) or `-Sideload` (self-signed). Builds Go server + web export, stages payload, publishes the launcher self-contained, runs `makeappx pack`, and (sideload only) `signtool sign`. Version must increase for every Store upload.
- `Install-Vaidyantra.ps1` (sideload): trusts the test cert, `Add-AppxPackage`, installs WebView2 if missing, prints how to uninstall. `Repair-Vaidyantra.ps1`: full integrity check and re-extract.
- `validate-msix.ps1`: unpack with `makeappx unpack`, check manifest schema, every referenced asset exists, no file over the Store limits, payload hashes match, no secrets or `.env` files, no demo flags.
- `STORE-LISTING.md`: Store description, short description, features, keywords, age rating notes, privacy policy URL, support URL, category (Medical or Business), accurate statements only. Say it is software for hospital operations that runs locally, and do not claim clinical certification, regulatory approval or an AI capability that is not implemented. Include a Partner Center checklist (account, app name reservation, package identity values, certification notes with test credentials flow for the reviewer, privacy policy, age rating questionnaire).

## CI

`.github/workflows/vaidyantra-msix.yml` on `windows-latest`: setup Go and .NET 8, find `makeappx`/`signtool` in the Windows SDK, build, validate, install the sideload package with the test cert, launch it, wait for the sign-in page, run a short browser smoke (set up first admin, sign in), uninstall, and upload both MSIX files and SHA256SUMS as artifacts. Trigger on `windows/**` changes and `workflow_dispatch`. Do not push to main while a publishing run is in flight (concurrency cancels it).

## Verification on a real Windows machine (required, not optional)

CI on a hosted runner did not reproduce the OrderRestro AppData bug; a real Windows 11 machine did. After CI passes, test on the owner's Windows computer over SSH:
1. Fresh install of the sideload MSIX (trust cert, `Add-AppxPackage`).
2. Launch in the desktop session (a scheduled task can run a script inside the logged-in desktop session when SSH runs in session 0).
3. Check: window appears in under 5 s, backend ready in under 30 s cold, first-run setup works, admin sign-in works, create a patient and an appointment, close and reopen (data persisted), reboot or kill process (clean recovery), update install over the previous version keeps data, uninstall removes the app.
4. Measure memory and startup times, collect logs, and record exact results. Never screenshot the whole desktop; capture only the Vaidyantra window.
5. Run `Get-AppxPackage`, `Get-WinEvent` application errors, and Windows App Certification Kit (`appcert.exe`) and fix every failure it reports.

## Deliverables

- `Vaidyantra-<ver>-Store.msix` (unsigned, for Partner Center) and `Vaidyantra-<ver>-Sideload.msix` + `Install-Vaidyantra.ps1`, `Repair-Vaidyantra.ps1`, `SHA256SUMS`, copied to `~/Downloads/Vaidyantra-<ver>/`.
- `docs/windows/VERIFICATION.md` with the exact commands run, results, versions, timings, and what was not verified.
- Commit and push to `main` only after the Windows run passes; plain commit messages, no co-author trailers.

## Do not

- Do not claim Store certification, clinical approval, or tests you did not run.
- Do not use the production host 192.168.1.40 for any testing.
- Do not bundle real patient data or secrets.
