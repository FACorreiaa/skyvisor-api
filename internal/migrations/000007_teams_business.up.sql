-- Business teams + logistics entitlements support.
alter table accounts drop constraint if exists accounts_plan_check;
alter table accounts
    add constraint accounts_plan_check check (plan in ('free', 'pro', 'business'));

create table teams (
    id uuid primary key,
    name text not null,
    owner_account_id uuid not null references accounts (id) on delete cascade,
    invite_code text not null unique,
    created_at timestamptz not null default now()
);

create unique index teams_owner_unique on teams (owner_account_id);

create table team_members (
    team_id uuid not null references teams (id) on delete cascade,
    account_id uuid not null references accounts (id) on delete cascade,
    joined_at timestamptz not null default now(),
    primary key (team_id, account_id)
);

create unique index team_members_account_unique on team_members (account_id);

alter table watches
    add column team_id uuid references teams (id) on delete set null;

create index watches_team_active_idx on watches (team_id) where status = 'active' and team_id is not null;
