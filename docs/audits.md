# Page diagnostics

[Check a page](#check-a-page) · [Screenshots](#screenshots) · [Accessibility](#accessibility) · [Web Vitals](#web-vitals) · [Lighthouse](#lighthouse) · [Inspect](#inspect) · [Compare](#compare) · [Reports](#reports) · [CI](#ci-budgets)

Start your development server, replace `localhost:3000` with your URL, and put options after the URL. Zinc uses HTTP for loopback addresses and HTTPS for public hostnames. Specify the scheme explicitly for other HTTP servers.

Each local audit starts with a fresh profile and closes the browser when it finishes. Use public pages or disposable test accounts. On macOS, automated Chromium sessions use a mock keychain. The profiles used by `zinc run` are separate.

## Check a page

```sh
zinc check localhost:3000
zinc check localhost:3000 --browser firefox@esr
zinc check localhost:3000 --wait "#app" --delay 500 --json -o metrics.json
```

Read timings in milliseconds, transfer sizes in bytes in JSON, and CLS as a unitless score. The summary includes TTFB, FCP, LCP, layout shifts, DOMContentLoaded, load, request counts, transferred bytes by resource type, console errors, failed requests, broken images and element count.

The observation window ends after page load, any requested selector and the settling delay. Observed blocking sums the portion of each long task over 50 ms after FCP during that window. Use Lighthouse for its standardized TBT metric. Unsupported or unobserved timings appear as `n/a` or JSON `null`.

### Browser and viewport options

| Option | Behavior |
| --- | --- |
| `--browser chrome@stable` | Default. Accepts Zinc targets, including exact versions. |
| `--cache` | Resolve the browser from the local cache. The page and any missing audit libraries can use the network. |
| `--width 1440 --height 900` | Set the viewport in CSS pixels. |
| `--mobile` | Emulate a mobile viewport in Chromium, defaulting to 390 × 844. |
| `--dark` | Request a dark color scheme in Chromium. |
| `--wait ".ready"` | Wait for the selector to exist in the document. |
| `--delay 300` | Wait this many milliseconds after load and selector matching. |
| `--timeout 60s` | Limit an individual browser session. Browser installation happens first. |

Chrome for Testing, installed Chrome (`chrome@system`), Chromium and Edge use the DevTools Protocol. Firefox uses WebDriver BiDi. Older builds may lack required protocol commands. If your Linux distribution limits sandboxed browser launches, try `--browser chrome@system` with the packaged Chrome build. For a narrow Firefox viewport use `--width 390 --height 844`. Safari supports `list` and `run` only. Run `zinc <command> --help` for the options supported by each command.

## Screenshots

`snap` and `screenshot` are aliases. A single capture defaults to `screenshot.png`. Choose an output extension or set `--format png`, `jpeg` or `webp` where the browser supports it.

```sh
zinc snap localhost:3000 --full -o page.png
zinc snap localhost:3000 --wait ".hero" --selector ".hero" -o hero.png
zinc screenshot localhost:3000 --mobile --dark --no-animations -o mobile.png
zinc snap localhost:3000 --clipboard
zinc snap localhost:3000 --browsers chrome@stable,firefox@esr --sizes 375x812,768x1024,1440x900 -o screenshots
```

For a matrix, `-o` names a directory. Zinc writes one image per browser and viewport. Add `--json` for a file manifest. Clipboard mode copies one PNG. Linux requires `wl-copy` on Wayland or `xclip` on X11.

## Accessibility

```sh
zinc a11y localhost:3000
zinc a11y localhost:3000 --selector "main" --json -o accessibility.json
zinc a11y localhost:3000 --fail-on serious
```

Zinc runs [axe-core](https://github.com/dequelabs/axe-core) against the rendered document or a selected subtree. Each failed rule includes its impact, affected elements, a suggested fix and a help link. Review incomplete checks separately. Verify keyboard navigation, focus order and screen reader behavior manually.

Impact levels in increasing order are `minor`, `moderate`, `serious` and `critical`. With `--fail-on serious`, serious and critical violations return exit code 2. Without a threshold Zinc prints the findings and exits successfully if the audit ran.

## Web Vitals

```sh
zinc vitals localhost:3000
zinc vitals localhost:3000 --interactive --duration 30s
zinc vitals https://example.com --field --mobile --json
```

- **Local** records a single page session using [web-vitals](https://github.com/GoogleChrome/web-vitals). Click or type in the interactive window and keep it open for the observation period. INP needs an interaction and browser support.
- **Field** requests page-level 75th percentiles over a rolling 28-day period for desktop by default, or phones with `--mobile`. Use `--field` only for public URLs. The request sends the URL, including its query string, to Google. Remove sensitive parameters first.

### Field providers and caching

Without a key, Zinc requests real-user metrics from the [PageSpeed Insights API](https://developers.google.com/speed/docs/insights/v5/get-started). The public quota is shared. Google plans to remove field data from this API. For regular use, set the optional `CRUX_API_KEY` environment variable to query the [CrUX API](https://developer.chrome.com/docs/crux/api/) directly.

`vitals --field` and `report --field` reuse successful field measurements for **24 hours**. Desktop and mobile entries are separate. Empty responses and errors are never cached. Switching providers starts a separate cache. Zinc saves normalized metrics under `~/.zinc/cache/field/`. Cache filenames are hashes, and the stored data excludes URLs and API keys. `zinc cache prune` clears these entries along with downloaded browsers. Local measurements and Lighthouse always run fresh.

If PageSpeed has no data or is unavailable, or Google returns HTTP 429, Zinc warns on stderr. Reports retain any available field records and continue with the local checks. If the requested page data is unavailable from PageSpeed, `vitals --field` runs a local browser session. Check the JSON `source` before using its values as real-user data. Origin metrics never substitute for page metrics. An invalid explicit CrUX key returns an error.

On first use, Zinc fetches the pinned axe-core or web-vitals browser bundle from jsDelivr and verifies its SHA-256 digest. It checks the cached copy before each use.

## Lighthouse

Install the optional runner with Node.js 22.19+ and npm. Other commands work without Node.js unless you request Lighthouse in a report.

```sh
zinc lighthouse install
zinc lighthouse localhost:3000
zinc lighthouse localhost:3000 --mobile --runs 3 --json -o lighthouse.json
zinc lighthouse localhost:3000 --format html --open
```

The default preset is desktop. With an odd number of runs from 1 to 15, Zinc selects the run with the median Performance score. `--json` writes the full [Lighthouse](https://github.com/GoogleChrome/lighthouse) result to stdout or the file named by `-o`. Lighthouse requires a Chromium browser.

## Inspect

```sh
zinc inspect localhost:3000 --console --network
zinc inspect localhost:3000 --seo --fonts --images -o assets.json
zinc inspect localhost:3000 --headers --cookies
zinc inspect localhost:3000 --dom -o page.html
zinc inspect localhost:3000 --har -o network.har
zinc inspect localhost:3000 --coverage -o coverage.json
zinc inspect localhost:3000 --pdf -o page.pdf
```

The default view includes console, network and SEO data. `--cookies` lists names visible to the document. `--headers` redacts common credential headers. The compact HAR includes HTTP request URLs without query strings, status, duration and transfer size. It omits headers, payloads and cookies. PDF and raw JavaScript/CSS coverage require Chromium.

## Compare

```sh
zinc compare localhost:3000 https://example.com
zinc compare localhost:3000 --browsers chrome@stable,firefox@esr --json
zinc compare before.png after.png --diff changes.png
```

The table shows the second measurement minus the first. Use the same viewport and exact browser versions when tracking regressions. Pixel comparison highlights every changed pixel in red and requires two PNG or JPEG images of equal dimensions.

## Reports

```sh
zinc report localhost:3000 --open
zinc report localhost:3000 --lighthouse -o artifacts/homepage
zinc report https://example.com --lighthouse --runs 3 --field -o artifacts/public
```

Choose a new directory for each run. The default is `zinc-report/`. Open `index.html` offline for the comparison. Keep the source files for detailed analysis.

| Data | How Zinc collects it | Files |
| --- | --- | --- |
| Local observations | Two clean sessions, desktop and a 390 × 844 mobile viewport. Each records timings, traffic, console messages, accessibility findings and a screenshot. Firefox uses the viewport size only. | `metrics.json`, `a11y.json`, `network.har`, `console.json`, their `-mobile` counterparts and `screenshots/` |
| Lighthouse | `--lighthouse` runs both desktop and mobile presets in Chromium. Run `zinc lighthouse install` once. With `--runs 3`, Zinc selects the median Performance run independently for each device. | `lighthouse.html` and `lighthouse.json` for desktop, plus `lighthouse-mobile.html` and `lighthouse-mobile.json`. With `--mobile` the primary files hold mobile results and the other pair uses `-desktop`. |
| Real users | `--field` requests desktop and phone data from PageSpeed Insights or directly from CrUX with an optional key. See [field providers and caching](#field-providers-and-caching). | `field.json` when data is available |

The summary includes Lighthouse scores, FCP, LCP, TBT, CLS, Speed Index, audit counts, estimated savings and examples of affected resources. Open the full Lighthouse HTML files for all audits, the filmstrip and detailed tables. The local viewport checks use your network. Lighthouse uses its own emulation and throttling settings. Scores can differ from [PageSpeed Insights](https://developers.google.com/speed/docs/insights/v5/about).

Field data covers 28 days. Each table shows the 75th percentile and the share of good, intermediate and poor experiences. Zinc keeps page and origin results separate. A missing LCP or CLS prevents assessment. If INP alone is missing, the assessment uses LCP and CLS. Local blocking time cannot substitute for INP.

Reuse a saved snapshot for the same URL with `zinc report https://example.com --field-file artifacts/public/field.json`. This skips all field API requests and preserves the snapshot’s original collection period. Use `--field` for automatic lookups with the 24-hour cache.

Review artifacts before sharing. Screenshots, rendered HTML, URLs, console messages and reports can contain private data.

## CI budgets

```sh
zinc check localhost:3000 --max-lcp 2500 --max-cls 0.1 --max-js 500kb --fail-on-console-error
zinc check localhost:3000 --config zinc.json --json -o checks.json
```

Example `zinc.json`

```json
{
  "browsers": ["chrome@stable", "firefox@esr"],
  "viewports": ["desktop", "mobile"],
  "budgets": {
    "lcp": 2500,
    "javascript": "500kb",
    "requests": 100,
    "consoleErrors": true
  }
}
```

The config is opt-in. Flags override file values. Use `--max-requests` for request count and `--max-js` for transferred JavaScript (1 KB = 1,000 bytes). A mobile Firefox run uses a narrow viewport. A missing metric with a configured budget fails the check. Multi-run JSON is an array.

| Exit code | Meaning |
| --- | --- |
| 0 | Command completed within all requested thresholds. |
| 1 | Invalid input, missing dependency or execution error. |
| 2 | A performance budget or accessibility threshold failed. |
