# What we need from Nirmal

The Go rewrite builds, tests and runs without any of the items below. The app works on the Free plan with built-in pricing (₹99/month, no GST), and CI produces unsigned test installers. Each item here unlocks one piece of the paid product.

Nothing has been created in any cloud account. Every account, key and payment setup below is for Nirmal to create and own.

## 1. Signing key for licences and pricing (needed first)

- [ ] Run `go run ./cmd/licensetool keygen` on a trusted machine.
- [ ] Keep the **private** key offline, in a password manager. Anyone who has it can create PRO licences.
- [ ] Add the **public** key as the GitHub Actions variable `LICENCE_PUBLIC_KEY`.

## 2. Storage bucket for pricing and telemetry (Cloudflare R2, as discussed)

- [ ] A Cloudflare account, with an R2 bucket that is publicly readable on a domain (for example `cdn.orbpro.in`).
- [ ] Upload the signed pricing file: `licensetool pricing -version 1 -price 99 -checkout <payment link>`, saved as `pricing.json`.
  - The PRO feature list in that file must include every PRO key: `watchlist`, `mtf_radar`, `scale_out`, `monte_carlo`, `indicators`, `breakout_badge` and `top_pick` (the #1 Top Mover card). Any key left out becomes free. `licensetool` from this version or later writes all of them; a file signed with an older `licensetool` has to be re-signed.
- [ ] Set its URL as the GitHub variable `PRICING_URL`.
- [ ] Decide whether we want usage telemetry at all. If yes, the endpoint that receives batches goes in `TELEMETRY_URL`. The app only sends after the user opts in, and it never sends emails, symbols or trades.

## 3. Payment gateway with recurring billing

- [ ] An account with an Indian gateway that supports subscriptions or UPI AutoPay, such as Razorpay Subscriptions, Cashfree Subscriptions or PayU. This needs KYC under the business name.
- [ ] A ₹99/month plan (no GST), and the hosted checkout link for it.
- GST is off for now. If it is needed later, get a GSTIN and publish a new pricing file with `-gst 18`; the app then shows the price with GST without a new release.
- [ ] The webhook secret, which the activation endpoint needs (item 4).

## 4. Small activation endpoint (optional; licence keys can be emailed by hand at first)

This is a single Cloudflare Worker next to the bucket, with two routes the app already calls:

- `POST /v1/activate` with `{email, subscription_id, device_id}`. It checks the subscription with the gateway and returns a signed licence key.
- `POST /v1/refresh` with `{licence_id, device_id}`. It returns a renewed key when the subscription is still active.

It needs the private signing key as a Worker secret, plus the gateway webhook to record renewals. Its URL goes in the GitHub variable `API_BASE`. If Nirmal wants it, we can write this Worker, but it has to be deployed from his account.

## 5. Code signing, so installers open without warnings

- [ ] **macOS:** an Apple Developer account (US$99/year), a Developer ID Application certificate, and an app-specific password for notarisation. These go in the secrets `APPLE_CERT_P12_BASE64`, `APPLE_CERT_PASSWORD`, `APPLE_SIGNING_IDENTITY`, `APPLE_ID`, `APPLE_TEAM_ID` and `APPLE_APP_PASSWORD`. Without them, testers must right-click the app and choose Open.
- [ ] **Windows:** a code-signing certificate (OV or EV), or Azure Trusted Signing. Without one, SmartScreen warns on first run. The signing step is not wired in yet because it depends on which option is chosen.

## 5b. Self-update (built; switched off until these exist)

The app checks a signed `update.json` every 30 minutes and offers **Update now**. It downloads the installer for the user's OS, checks its SHA-256, then installs. On Windows it runs the setup wizard, on Mac it swaps the app in place and reopens it, and on Linux it opens the .deb in Software Install. CI writes and signs `update.json` for every release.

- [ ] Run `go run ./cmd/licensetool keygen` a second time, for an **update** key pair. It is separate from the licence key, so CI never holds the key that makes PRO licences. Add the private key as the GitHub secret `UPDATE_SIGNING_KEY` and the public key as the variable `UPDATE_PUBLIC_KEY`.
- [ ] **Public download location.** The OrbPro repo is private, so users' apps cannot download from its Releases. Choose one:
  - Make the repo public. Then set `UPDATE_URL` to `https://github.com/Artificial-Unintellegence/OrbPro/releases/latest/download/update.json` and nothing else is needed.
  - Or create a separate public repo just for releases, or use the R2 bucket. Set `UPDATE_ASSET_BASE` to where the installers are copied, and `UPDATE_URL` to where `update.json` is copied. Copying them there needs a token or bucket credentials as a CI secret.

## 6. Market data feed

The prototype used Yahoo Finance's unofficial endpoints, and so does this build, for prices and charts. There is no agreement or SLA, and Yahoo can rate-limit or change these endpoints at any time.

Yahoo's top-movers screener and company-summary endpoints (market cap, ROE, P/E, sector) now require a session token. The Python app got that token through yfinance. The Go build does not work around this. For now it scans a built-in list of about 90 liquid NSE stocks, and those fields show N/A.

- [ ] Choose a licensed feed for a paid product, such as a broker API (Zerodha Kite Connect, Upstox, Dhan, Angel SmartAPI) or a licensed vendor (TrueData, Global Datafeeds). The data layer is one Go interface (`internal/market.Provider`), so swapping the source does not touch the rest of the app.
- [ ] Check what the feed's terms allow for redistribution to paying users.

## 7. Legal and website

- [ ] Have a lawyer review the SEBI non-advisory disclaimer (the text is in `internal/app/app.go`, `Disclaimer`) and the website copy.
- [ ] Terms of service, a privacy policy (we collect an email and optional telemetry) and a refund policy. Indian gateways require these before going live.
- [ ] The `orbpro.in` domain and website, with the same disclaimer as the app.
- [ ] For the landing page in `website/`: the domain (`www.orbpro.in`) and a Cloudflare Pages project connected to this repo, with output directory `website`. Steps are in `website/README.md`.
- [ ] A support email for the Linux package's maintainer field. It currently says `support@orbpro.in`, which is a placeholder.

## 8. Decisions

- [ ] **32-bit Windows:** CI builds a 32-bit installer as the spec asks. Do we still need it? Very few PCs run 32-bit Windows 10/11 now.
- [ ] **CI trigger:** the spec says to build only on an explicit release, but KK asked for a build on every push to `main`, so CI does that. Each build publishes its installers as a GitHub Release (only the newest 5 are kept), because the org's Actions artifact storage is full. Clearing old artifacts in the other repos or raising that limit would let CI use artifacts again if preferred.
- [ ] **What Free includes:** Free currently matches stock-pro-desk. That means the scanner, sizer, chart, journal, swing tab and alerts. PRO adds the custom watchlist, the Gap & MTF radar with CSV, the scale-out projection, the Monte Carlo verdict with risk of ruin, the indicator strip, the breakout proximity badge and the #1 Top Mover card. The list is in the signed pricing file, so it can change without a new app release.
