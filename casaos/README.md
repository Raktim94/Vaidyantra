# CasaOS / ZimaOS package (draft)

The manifest is a draft for a synthetic, single-facility demo. It is not an installable release until the referenced image has been published and the manifest has been tested on CasaOS or ZimaOS. The demo does not verify staff identities and must never contain real patient data.

The app binds to loopback; on the host, open `http://127.0.0.1:18080`. A different machine cannot connect with this configuration. Before installation, change the database password in both the database environment and the app's `DATABASE_URL` to the same unique alphanumeric value. Back up the PostgreSQL data directory before updates. The template has not been submitted to an app store.
