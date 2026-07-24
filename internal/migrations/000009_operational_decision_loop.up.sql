create table operational_cases (
    id uuid primary key,
    account_id uuid not null references accounts (id) on delete cascade,
    kind text not null check (kind in ('shipment', 'passenger', 'crew', 'aircraft', 'other')),
    reference text not null,
    title text not null,
    description text not null default '',
    trip_id uuid references trips (id) on delete set null,
    flight_numbers jsonb not null default '[]'::jsonb,
    status text not null check (status in ('open', 'monitoring', 'action_required', 'resolved', 'closed')),
    severity text not null check (severity in ('low', 'medium', 'high', 'critical')),
    owner text not null default '',
    escalation_policy text not null default '',
    handoff_deadline timestamptz,
    sla_deadline timestamptz,
    sla_currency text not null default '',
    sla_value_minor bigint not null default 0 check (sla_value_minor >= 0),
    failure_cost_minor bigint not null default 0 check (failure_cost_minor >= 0),
    approved_alternatives jsonb not null default '[]'::jsonb,
    created_at timestamptz not null,
    updated_at timestamptz not null,
    closed_at timestamptz,
    unique (account_id, kind, reference)
);

create index operational_cases_account_status_updated_idx
    on operational_cases (account_id, status, updated_at desc);
create index operational_cases_trip_idx
    on operational_cases (trip_id) where trip_id is not null;

create table decision_records (
    id uuid primary key,
    case_id uuid not null references operational_cases (id) on delete cascade,
    account_id uuid not null references accounts (id) on delete cascade,
    signal_type text not null,
    signal_source text not null,
    signal_observed_at timestamptz not null,
    evidence jsonb not null default '{}'::jsonb,
    prediction_type text not null,
    predicted_probability double precision check (predicted_probability between 0 and 1),
    confidence double precision check (confidence between 0 and 1),
    horizon_minutes integer not null default 0 check (horizon_minutes >= 0),
    model_version text not null default '',
    scope_airport text not null default '',
    scope_airline text not null default '',
    scope_route text not null default '',
    recommendation_type text not null,
    recommendation text not null,
    rationale text not null default '',
    proposed_action text not null default '',
    approval_required boolean not null default false,
    state text not null check (state in ('proposed', 'approved', 'rejected', 'executed', 'evaluated')),
    action jsonb,
    outcome jsonb,
    created_at timestamptz not null,
    updated_at timestamptz not null
);

create index decision_records_account_created_idx
    on decision_records (account_id, created_at desc);
create index decision_records_case_created_idx
    on decision_records (case_id, created_at);
create index decision_records_evaluated_idx
    on decision_records (account_id, updated_at desc) where outcome is not null;

create table case_audit_events (
    id uuid primary key,
    case_id uuid not null references operational_cases (id) on delete cascade,
    account_id uuid not null references accounts (id) on delete cascade,
    event_type text not null,
    actor_id text not null default '',
    actor_type text not null default '',
    payload jsonb not null default '{}'::jsonb,
    created_at timestamptz not null
);

create index case_audit_events_case_created_idx
    on case_audit_events (case_id, created_at);
create index case_audit_events_account_created_idx
    on case_audit_events (account_id, created_at desc);
