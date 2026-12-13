# CasaOS / ZimaOS package (draft)

A single-facility Vaidyantra install: the app plus its PostgreSQL database. There is **no demo data and no built-in account**.

1. Install the app. Before installing, change the database password (`change-this-database-password`, used in both services) to a unique alphanumeric value.
2. Open the app's container log and copy the setup token printed after `FIRST-RUN SETUP`.
3. Open the app, paste the token, name the facility and create the administrator. Setup then closes for good.
4. From **Team**, add each colleague with a role and a temporary password; they choose their own at first sign-in.

Plain HTTP on a trusted local network works (the session cookie is then not marked Secure). Put HTTPS in front of it before exposing it any wider. Back up the PostgreSQL data directory before updates.

## Status

The manifest pins `ghcr.io/raktim94/vaidyantra:0.2.0`, which must be published (the **Publish demo image** workflow, run by hand) before the manifest can pull. It has not been tested in the CasaOS or ZimaOS interface and has not been submitted to an app store. The earlier `0.1.0` image is demo-only and has no setup flow.
