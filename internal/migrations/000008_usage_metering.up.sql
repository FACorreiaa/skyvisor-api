create table usage_daily (
    account_id uuid not null references accounts (id) on delete cascade,
    day date not null,
    mcp_reads integer not null default 0,
    mcp_actions integer not null default 0,
    assistant_calls integer not null default 0,
    primary key (account_id, day)
);

create index usage_daily_day_idx on usage_daily (day);
