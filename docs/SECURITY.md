# Security

## Trust boundaries

The internet reaches only Nginx and predefined public handlers. The single owner authenticates to admin. The application trusts forwarded client information only from configured reverse proxies. CLI account recovery requires operator access to the data volume. Files and imported content are untrusted inputs, even when submitted by the owner.

## Controls

- Require a minimum 15-character owner password. Use Argon2id through the Go cryptographic library. Allow one password verification at a time, up to five attempts per IPv4 address or IPv6 /64 and fifteen attempts site-wide in a rolling minute. Login throttling is independent of the submitted username and returns HTTP 429 with a retry delay. Store digests of random session identifiers. Issue a fresh session after login, revoke sessions on password rotation, enforce expiry and use HttpOnly SameSite cookies with Secure in HTTPS environments. [OWASP authentication guidance](https://cheatsheetseries.owasp.org/cheatsheets/Authentication_Cheat_Sheet.html)
- Require a session-bound CSRF token for admin mutations and same-origin checks when browser origin data is supplied. Apply CSRF to login and stream bounds to all upload routes. Keep admin, private files and previews no-store and noindex.
- Use strict same-origin CSP, frame denial, nosniff, referrer and feature restrictions. Serve HSTS in the HTTPS production configuration. Disallow inline scripts and rendering uploaded markup.
- Escape templates by default. Render Markdown without raw HTML and unsafe URL protocols. Use parameterized SQL and optimistic concurrency checks.
- Generate storage IDs. Validate real media type and dimensions, strip public image metadata, reject unsafe SVG, and check signed-in or public snapshot authorization at the actual endpoint. Keep private trees outside Nginx roots. Serve uploaded PDF attachments as downloads.
- Bound ZIP expansion, XML input, text extraction, import jobs and request size. Treat document instructions as text and require human review. External transfer requires explicit approval where offered.
- Audit authentication and state changes without private content or credentials. Store credentials and backups outside Git and restrict backup access.

## Source material

- [OWASP password storage](https://cheatsheetseries.owasp.org/cheatsheets/Password_Storage_Cheat_Sheet.html)
- [OWASP file upload](https://cheatsheetseries.owasp.org/cheatsheets/File_Upload_Cheat_Sheet.html)
- [NIST SP 800-63B](https://pages.nist.gov/800-63-4/sp800-63b.html)
