# Config and env

- Each binary reads its configuration once, at start, in `internal/platform/config` through `pkg/env` (`Required`, `String`); `main` passes the result down. No `os.Getenv` elsewhere.
- Node: `HOSPITAL_ID`, `DATABASE_URL`, `NATS_URL`, `HTTP_ADDR`, `LOG_LEVEL`. PD: `PD_ID`, `PD_DATA_DIR`, `HTTP_ADDR`.
- A new variable is added to the config struct, to `.env.example` and to `deploy/compose/docker-compose.yml` in the same change.
- `.env` files stay local and are never committed or read by an AI session.

Related: [security](security.md). Community depth: skill `golang-project-layout`.
