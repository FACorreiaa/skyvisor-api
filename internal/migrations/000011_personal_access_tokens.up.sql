-- Long-lived personal access tokens for the remote MCP connector.
-- Only a SHA-256 hash is stored; the plaintext is shown once at creation.
-- issuer/subject snapshot the owning identity so PAT auth resolves the same
-- account as the OIDC path without a separate lookup table.
create table personal_access_tokens (
    id uuid primary key default gen_random_uuid(),
    account_id uuid not null references accounts (id) on delete cascade,
    issuer text not null,
    subject text not null,
    name text not null,
    token_hash bytea not null unique,
    created_at timestamptz not null default now(),
    expires_at timestamptz,
    last_used_at timestamptz,
    revoked_at timestamptz,
    constraint personal_access_tokens_name_not_blank check (btrim(name) <> '')
);

create index personal_access_tokens_account_idx on personal_access_tokens (account_id);
