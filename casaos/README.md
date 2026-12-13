# CasaOS / ZimaOS package (draft)

The manifest is a draft for a synthetic, single-facility demo. The pinned image `ghcr.io/raktim94/vaidyantra:0.1.0` is publicly pullable for amd64 and arm64. The manifest has not yet been tested in the CasaOS or ZimaOS interface. The demo does not verify staff identities and must never contain real patient data.

The app binds to loopback; on the host, open `http://127.0.0.1:18080`. A different machine cannot connect with this configuration. Before installation, change the database password in both the database environment and the app's `DATABASE_URL` to the same unique alphanumeric value. Back up the PostgreSQL data directory before updates. The template has not been submitted to an app store.

## Verification

On 13 December 2026, the local Compose image built on an amd64 Docker host at `192.168.1.40`. The PostgreSQL container became healthy, `/healthz`, `/` and `/staff/` returned success, a synthetic staff login and protected scheduling request succeeded, and an unapproved Host header was rejected. The host's default Docker address pools were exhausted, so the test used an isolated, explicitly chosen non-overlapping subnet. The published amd64 image was also pulled anonymously and returned a healthy response. The test containers were stopped afterward. This was not a CasaOS UI installation, arm64 test, physical-device test, or browser sign-in test.
