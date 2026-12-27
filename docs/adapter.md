# Browser profile adapter contract

Dot Deck delegates browser operations to an externally installed and explicitly authorized executable. It uses argument arrays (not shell evaluation), runs one profile at a time and requires bounded JSON on stdout. The adapter is not bundled and must enforce its own authorization. Never grant access to browser cookies, credentials, unapproved profiles or hidden content.

Call pattern: `browser-hand-profile PROFILE OPERATION [OPTIONS]`.

| Operation | Arguments | Required output |
|---|---|---|
| tabs | `--query chatgpt.com/` | `{"success":true,"tabs":[{"id":"tab-123","title":"Conversation","url":"https://chatgpt.com/c/00000000-0000-4000-8000-000000000001"}]}` |
| evaluate | `--target-id tab-123 --code <script>` | `{"success":true,"result":<script result>}` |
| open | `--url <exact HTTPS ChatGPT URL> --page-name <unique name>` | `{"success":true,"target":{"id":"tab-123","url":"<url>"},"pageName":"<unique name>","created":true,"reusedExistingTab":false}` |
| close | `--target-id tab-123` | `{"success":true,"closed":true,"targetId":"tab-123","url":"<exact original URL>"}` |

Errors should return `{"success":false,"error":"permission denied"}` or a nonzero exit without sensitive data. Implement these operations using the browser's normal authorized control mechanism. Do not emulate session tokens or bypass website/browsing permissions. Use the built-in `--demo` for testing without a real adapter. The code validates selected paths and tab identities before interacting; the adapter must not silently retarget another tab.
