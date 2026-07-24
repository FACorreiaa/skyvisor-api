# SkyVisor API

Production-oriented Go API for SkyVisor web, native, and MCP clients. It uses Chi, PostgreSQL with pgx, OIDC discovery and JWT validation, Server-Sent Events, an Aviationstack adapter, and an optional Google GenAI assistant.

## Identity boundary

Every `/v1` route requires an OIDC JWT in `Authorization: Bearer <token>`. At startup the API discovers the configured issuer and builds a verifier that validates the signature, issuer, audience, and expiry. The stable `sub` claim becomes the trip owner key; clients cannot choose or override it.

Configure:

```sh
OIDC_ISSUER_URL=https://identity.example.com
OIDC_AUDIENCE=https://api.skyvisor.app
```

The provider must publish a standard discovery document and JWKS. Give the API an access token intended for `OIDC_AUDIENCE`, not a refresh token. `/v1/me` returns the verified principal for integration diagnostics without returning the source token.

## PostgreSQL boundary

Trips and ordered flight references are durable and scoped by OIDC subject. PostgreSQL queries are parameterized and context-aware; multi-row writes use a transaction. `/readyz` checks the pool with a bounded deadline while `/healthz` remains a process liveness check.

Migrations are embedded and applied by `cmd/migrate` or the Helm Job. For local convenience, set `AUTO_MIGRATE=true` so the API process also runs them on start (default **off** so multi-replica production keeps Job-only deploys).

```sh
cp .env.example .env
export DATABASE_URL='postgres://skyvisor:password@127.0.0.1:5432/skyvisor?sslmode=disable'
# either:
go run ./cmd/migrate && go run ./cmd/api
# or with AUTO_MIGRATE=true in .env:
go run ./cmd/api
```

The initial migration in `internal/migrations` should receive the same production DBA review as any schema change. Use `sslmode=verify-full` with a trusted root certificate outside local development.

## OIDC rollout

1. Register one API/resource audience in the selected OIDC provider.
2. Register web, iOS, and Android as public clients using Authorization Code with PKCE.
3. Put `OIDC_ISSUER_URL`, `OIDC_AUDIENCE`, and `DATABASE_URL` in the encrypted `skyvisor-runtime` deployment secret.
4. Run `skyvisor-migrate` as a deployment job before the API rollout.
5. Verify `/healthz`, `/readyz`, and `/v1/me`, then test two separate subjects for trip isolation.

No client secret is required by this resource server. Browser and mobile client secrets must never be embedded in distributed applications.

## Product surface (Waves 1–3)

- Rich `/v1/flights/{number}` records (gates, delays, baggage, aircraft, live position, **inbound aircraft** when registration is known)
- `/v1/watches` continuous monitoring with a free-plan soft paywall (1 concurrent watch)
- **Auto-watch** on trip create/import (fills watches up to the plan limit)
- Change-detection worker → SSE + **email alerts** (`SMTP_*`, or log-only without SMTP)
- `PATCH /v1/me/preferences` for `email_alerts`
- Trip list enrichment + **connection risk** (`connections[]`, segment `connection_risk`)
- Trip-grounded **disruption assistant** (`POST /v1/assistant` with `trip_id`)
- **Pickup share links**: `POST /v1/watches/{id}/share`, public `GET /public/shares/{token}`
- **Push device registration**: `POST /v1/devices` (`ios` | `android` | `web`) for APNs/FCM wiring
- Entitlements on `/v1/me` plus **production Stripe** Checkout + Customer Portal + subscription webhooks (`STRIPE_*`)
- **APNs** push delivery for registered iOS devices (`APNS_*`); logs when not configured
- Local-only `BILLING_DEV_MODE=true` (forced off for `sk_live_` keys)
- **Business operational cases**: shipment/passenger dependencies, owners, deadlines, SLA value, failure exposure, and approved alternatives
- **Closed decision loop**: signal → prediction/confidence → recommendation → governed approval/action → actual outcome
- **Trust metrics**: measured precision, false-positive rate, median lead time, action success, avoided cost, and airport/airline/route breakdowns
- Append-only case audit events with human vs MCP-agent attribution

Provider observation archiving and model training remain fail-closed until the checklist in `DATA_RIGHTS.md` is completed. Customer operational records do not depend on those provider permissions.

```sh
# after deploying schema changes
go run ./cmd/migrate
```

## Verify

```sh
go test -race ./...
go vet ./...
go build ./cmd/...
```

Database contract tests use a disposable PostgreSQL database and are separated with a build tag:

```sh
export TEST_DATABASE_URL='postgres://skyvisor:password@127.0.0.1:5432/skyvisor_test?sslmode=disable'
go test -race -tags=integration ./internal/trips
```

CI runs unit tests, the migration command, PostgreSQL integration tests, vet, binary builds, and the container build.
