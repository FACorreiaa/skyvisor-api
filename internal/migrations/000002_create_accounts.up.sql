create table accounts (
    id uuid primary key,
    created_at timestamptz not null default now()
);

create table identities (
    issuer text not null,
    subject text not null,
    account_id uuid not null references accounts (id) on delete cascade,
    created_at timestamptz not null default now(),
    primary key (issuer, subject),
    constraint identities_issuer_not_blank check (btrim(issuer) <> ''),
    constraint identities_subject_not_blank check (btrim(subject) <> '')
);

create index identities_account_idx on identities (account_id);

alter table trips add column account_id uuid references accounts (id) on delete cascade;

-- Backfill: one account per distinct legacy owner subject. The original issuer
-- is unknown for pre-account rows, so they are parked under a sentinel issuer
-- and re-linked on the owner's first authenticated request.
do $$
declare
    owner record;
    new_account uuid;
begin
    for owner in select distinct owner_subject from trips loop
        new_account := gen_random_uuid();
        insert into accounts (id) values (new_account);
        insert into identities (issuer, subject, account_id)
        values ('urn:skyvisor:legacy', owner.owner_subject, new_account);
        update trips set account_id = new_account where owner_subject = owner.owner_subject;
    end loop;
end
$$;

alter table trips alter column account_id set not null;

drop index trips_owner_created_idx;
alter table trips drop constraint trips_owner_subject_not_blank;
alter table trips drop column owner_subject;

create index trips_account_created_idx
    on trips (account_id, created_at desc, id desc);
