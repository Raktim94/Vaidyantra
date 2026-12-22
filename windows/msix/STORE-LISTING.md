# Microsoft Store submission notes

## Rebuild with the Partner Center identity (required)

Reserve the app name in Partner Center, then copy **Product identity** values and run:

    ./windows/msix/build-windows-msix.ps1 -Mode Store -Version 1.0.8.0 `
      -Name "<Package/Identity/Name>" -Publisher "<Package/Identity/Publisher, CN=...>" `
      -PublisherDisplayName "<Package/Properties/PublisherDisplayName>"

Upload the resulting unsigned `.msix`; the Store signs it. Each upload needs a higher version; keep the last part 0.

## Listing text (accurate statements only)

- Name: Vaidyantra
- Short description: Hospital front desk, queues, laboratory and pharmacy workflows that run on your own computer.
- Description: Vaidyantra keeps patient registration, appointments, queues and hand-offs on this computer with its own private database. It starts when you open it and stops when you close it. First-time setup takes a few minutes in the app.
- Do not claim clinical certification, regulatory approval, or real-patient readiness; the software is pre-pilot.
- Category: Business (or Medical). Needs: runFullTrust (starts the bundled local database and server); no network access is required.
- Notes for certification: no sign-in is needed to open the app; first launch shows the setup wizard. Create any facility name and administrator to explore.
- Privacy policy URL and support URL are required by Partner Center; supply real ones.
