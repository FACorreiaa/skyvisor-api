create table webhook_integrations (
    id uuid primary key,
    account_id uuid not null references accounts (id) on delete cascade,
    name text not null,
    url text not null,
    events jsonb not null,
    enabled boolean not null default true,
    last_delivery_status text not null default '',
    last_delivery_at timestamptz,
    created_at timestamptz not null,
    updated_at timestamptz not null
);

create index webhook_integrations_account_enabled_idx
    on webhook_integrations (account_id, enabled, created_at);

create table webhook_deliveries (
    id uuid primary key,
    integration_id uuid not null references webhook_integrations (id) on delete cascade,
    account_id uuid not null references accounts (id) on delete cascade,
    event_type text not null,
    status text not null,
    status_code integer not null default 0,
    error text not null default '',
    attempted_at timestamptz not null
);

create index webhook_deliveries_account_attempted_idx
    on webhook_deliveries (account_id, attempted_at desc);
create index webhook_deliveries_integration_attempted_idx
    on webhook_deliveries (integration_id, attempted_at desc);
