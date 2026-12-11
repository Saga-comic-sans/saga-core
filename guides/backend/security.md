# Security

- **mTLS** on every inter-hospital link; certificate hierarchy in [pki-and-mtls](../../docs/pki-and-mtls.md). `deploy/pki/out/` holds dev keys: never read, copy or commit it.
- **Secrets** only through environment variables; never in code, logs, tests or the web bundle. `.env` files are never read or written by an AI session; edit `.env.example` and tell the owner.
- Source: the authentication and audit rules below follow [docs/api.md](../../docs/api.md).
- **Authentication**: session cookie (HTTP-only, Secure, SameSite); second factor before any patient-record read or write.
- **Authorisation** checks the role and the department on every handler; a hospital reads another hospital's record only through an active share with a purpose and an expiry.
- **Audit**: every read of a patient record and every write produces an `audit_events` row; the chain is verifiable.
- **Input**: validate at the edge from the OpenAPI schema; parameterised SQL only; limit body sizes.
- **Data**: no real patient data in tests, logs or AI tools; fixtures are synthetic.

Related: [http-api](http-api.md), [config-env](config-env.md). Community depth: skills `golang-security`, `security-and-hardening`.
