# Dot Deck

A lightweight, self-hosted dashboard for managing multiple **existing, authorized ChatGPT Dot and regular conversation tabs** from one workspace. A Go server embeds the responsive web UI; no OpenAI API key, model API calls, copied cookies or new ChatGPT sessions are required.

## Features
- Add, close, minimize, maximize and restore up to 16 conversation panels.
- Persian (RTL), English and Simplified Chinese (LTR) interface, with independent bidirectional message rendering, clickable safe links and persistent language/layout.
- Desktop Enter to send, Shift+Enter for a line break, and mobile Send/newline controls.
- Optional low-memory mode for saved regular conversations: opens an owned temporary tab for an explicit check or send and closes only that tab after verification. Uses 1/5/10/15-minute or manual polling while the dashboard is visible.
- Installable progressive web app (PWA), no service-worker message cache.
- Mirrors up to 60 mounted messages. Dot conversations also display bounded, expandable image previews and ordinary option-picker questions. Files, other rich controls, model selection, specialized approvals and older messages remain in the original conversation.

## Quick demo

Requires Go 1.22 or later; use a currently maintained Go release. No external Go modules.

```sh
go build -trimpath -o dot-deck .
./dot-deck --demo
```

Open http://127.0.0.1:18800. The demo adapter uses synthetic data and does **not** access a real browser or send real messages.

## Connect your own browser profiles

Dot Deck is a frontend and guarded browser adapter, **not** a browser extension or an authentication provider. To connect actual conversations, install and authorize a compatible Browser Hand profile adapter separately. Each profile must already be signed in and explicitly permitted to control its own browser tabs. The executable is supplied by the operator.

```sh
./dot-deck --wrapper /path/to/browser-hand-profile --profiles work,personal
```

The default profile IDs are generic `profile-1` through `profile-5`. Configure the comma-separated IDs to match your adapter. The UI discovers the configured profiles from the server. An adapter contract is described in [docs/adapter.md](docs/adapter.md).

Open the desired conversation in its browser or add a saved regular conversation URL from the correct profile. If the browser denies access, authorize the browser extension normally; never bypass its permissions.

## Phone access (optional)

The standard HTTP listener is **loopback only**. Local use trusts the OS account and local processes. Do not expose it directly on a public interface, tunnel or shared host.

For an owner's private Tailscale network, use the separate authenticated proxy listener:

```sh
# Create a private file containing your exact Tailscale login, with 0600 permissions.
./dot-deck --wrapper /path/to/browser-hand-profile --profiles work,personal \
  --tail-host YOUR-MACHINE.YOUR-TAILNET.ts.net:8443 \
  --tail-port 18801 --tail-user-file /path/to/private-owner-login-file
tailscale serve --bg --https=8443 http://127.0.0.1:18801
```

Use authenticated **Tailscale Serve**, not public Funnel. The proxy must supply trustworthy Tailscale identity headers and strip spoofed client-supplied headers. The local process and its host must be trusted; identity headers alone do not authenticate arbitrary local processes. Connect the phone to the same private tailnet, open the HTTPS address and install from the browser menu. Never expose the local listener through a public reverse proxy.

## Safety and limitations

- Every operation is scoped to the configured browser profile, exact tab ID and verified ChatGPT HTTPS path; never touch another tab or profile.
- Busy conversations, existing drafts, attachments, changed targets and unexpected editor structure fail closed. Exact draft comparison before one Send click; if delivery is uncertain, inspect the original tab and never automatically resend.
- No conversation text or image previews are persisted by the production server. Previews are derived from already-rendered attachment pixels, not original URLs or credentials. An option is clicked only on explicit user action, with exact message, question and option validation; uncertain clicks must be checked in the native conversation rather than repeated. The browser stores panel layout, conversation identifiers, and language preference in localStorage. Do not use a shared browser profile or shared OS account for private conversations.
- Browser page structures may change. The adapter can stop working when the site changes; the native interface remains the source of truth.
- This is an independent community project, not affiliated with or endorsed by OpenAI. Use only accounts and browser profiles you are authorized to control; follow applicable service terms.

## Development and tests

```sh
go test ./...
go vet ./...
CGO_ENABLED=0 go build -trimpath -o dot-deck .
```

Optional real Chromium UI regression suite: install Python Playwright, set `CHROME_BIN` to an installed Chromium/Chrome executable, then run `python3 ui_test.py`, `python3 lowram_ui_test.py`, `python3 rtl_ui_test.py`, `python3 links_ui_test.py`, `python3 chat_ui_test.py`, `python3 min_ui_test.py` and `python3 i18n_ui_test.py`. All tests use synthetic local inputs. Editor fixture tests require test-only npm dependencies; run `npm ci --ignore-scripts` in `tests/editor`, then build `fixture.bundle.js` with `npx --no-install esbuild fixture.js --bundle --platform=browser --outfile=fixture.bundle.js`. Run the two Python regression scripts with `CHROME_BIN` set.

Rich-content and Chinese-signature regression tests (synthetic browser and demo adapter, never a real ChatGPT account):

```sh
# Install Playwright in a test-only location or set PLAYWRIGHT_MODULE to an existing installation.
RICH_FIXTURE_OUTPUT="$PWD/rich-fixture.json" go test -run TestRichFixture -count=1
node rich-browser-test.cjs
node rich-ui-test.cjs
node brand-test.cjs
```

Set `CHROME_BIN` to an installed browser; otherwise use Playwright's installed Chromium. Build `dot-deck` before the UI tests.

Version: **1.16.1** (public configuration variant). The private deployment's host-specific configuration is deliberately not included.
