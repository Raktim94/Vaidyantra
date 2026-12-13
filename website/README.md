# Vaidyantra website

A standalone Next.js marketing and project-information website for the Vaidyantra outpatient reception prototype (synthetic data only). It links to the source repository and setup instructions; it is not the application itself.

## Run locally

Use Node.js 20.9 or later:

```sh
npm install
npm run dev
```

Open http://localhost:3000. Run `npm run build` for a production build. Set `NEXT_PUBLIC_SITE_URL` to the public origin before building to enable canonical URLs and a sitemap; the Docker build defaults to `https://vaidyantra.raktimranjit.in`. Without it, no canonical or sitemap URL is emitted.

## Deployment

The site is built as a Next.js standalone Docker image (`Dockerfile`, `docker-compose.yml`) and served on `127.0.0.1:9441`. `.github/workflows/vaidyantra.raktimranjit.in.yml` rebuilds and restarts it on pushes to `main` that touch this folder. A reverse proxy or tunnel must route `vaidyantra.raktimranjit.in` to that port.

The reception screenshot is an earlier synthetic reception screen from the Vaidyantra repository. The website describes the synthetic-only status and links to source documentation for current details. It does not collect visitor or patient data.
