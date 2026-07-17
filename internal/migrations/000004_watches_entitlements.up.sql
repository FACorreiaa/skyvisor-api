-- Entitlements live on the account so trip ownership and billing share one key.
alter table accounts
    add column plan text not null default 'free',
    add column watch_limit integer not null default 1,
    add column pro_trial_used boolean not null default false,
    add column stripe_customer_id text,
    add column stripe_subscription_id text;

alter table accounts
    add constraint accounts_plan_check check (plan in ('free', 'pro'));

-- Continuous flight watches power alerts and the soft free-tier paywall.
create table watches (
    id uuid primary key,
    account_id uuid not null references accounts (id) on delete cascade,
    flight_number varchar(8) not null,
    trip_id uuid references trips (id) on delete set null,
    status text not null default 'active',
    last_snapshot jsonb,
    last_event_type text,
    last_event_at timestamptz,
    created_at timestamptz not null default now(),
    updated_at timestamptz not null default now(),
    constraint watches_status_check check (status in ('active', 'stopped')),
    constraint watches_number_format check (flight_number ~ '^[A-Z0-9]{2,3}[0-9]{1,4}[A-Z]?$')
);

create unique index watches_account_flight_active
    on watches (account_id, flight_number)
    where status = 'active';

create index watches_active_idx on watches (status) where status = 'active';
create index watches_account_created_idx on watches (account_id, created_at desc);
