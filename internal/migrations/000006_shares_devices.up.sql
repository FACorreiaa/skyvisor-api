-- Public pickup share links for watched flights.
create table share_links (
    token text primary key,
    watch_id uuid not null references watches (id) on delete cascade,
    account_id uuid not null references accounts (id) on delete cascade,
    label text,
    expires_at timestamptz not null,
    created_at timestamptz not null default now(),
    constraint share_links_token_format check (token ~ '^[a-zA-Z0-9_-]{20,64}$')
);

create index share_links_watch_idx on share_links (watch_id);
create index share_links_account_idx on share_links (account_id);
create index share_links_expires_idx on share_links (expires_at);

-- Mobile push device tokens (APNs / FCM). Delivery is best-effort.
create table push_devices (
    id uuid primary key,
    account_id uuid not null references accounts (id) on delete cascade,
    platform text not null,
    token text not null,
    created_at timestamptz not null default now(),
    updated_at timestamptz not null default now(),
    constraint push_devices_platform_check check (platform in ('ios', 'android', 'web')),
    constraint push_devices_token_not_blank check (btrim(token) <> '')
);

create unique index push_devices_account_token_idx on push_devices (account_id, token);
create index push_devices_account_idx on push_devices (account_id);
