# StockPro marketing site

A static landing page for StockPro: `index.html`, `styles.css` and `assets/`. No build step, no backend, no JavaScript framework. It is not part of the Go app or its tests.

## Preview locally

```bash
cd website
python3 -m http.server 8080
```

Then open http://localhost:8080. Any static file server works (for example `npx serve website`).

## Deploy to Cloudflare Pages (later)

Nothing has been created in Cloudflare yet. When Nirmal has the account and domain:

1. In the Cloudflare dashboard, go to **Workers & Pages → Create → Pages → Connect to Git** and pick the OrbPro repo.
2. Build settings: **Framework preset** None, **Build command** empty, **Build output directory** `website`.
3. Production branch: `main`. Every push then redeploys the site.
4. Under **Custom domains**, add `www.orbpro.in` (and redirect `orbpro.in` to it).

Or deploy from a terminal with Wrangler, without connecting Git:

```bash
npx wrangler pages deploy website --project-name stockpro-site
```

## Before going live

- Replace the GitHub Releases links in the Download section with the public download URL (see the `TODO` in `index.html`). The repo is private, so those links only work for people with access.
- Keep the PRO price in sync with the signed `pricing.json`.
- Add Terms, Privacy and Refund policy pages and link them in the footer (Indian payment gateways require them).
- Have the disclaimer reviewed along with the in-app one (`internal/app/app.go`, `Disclaimer`).
