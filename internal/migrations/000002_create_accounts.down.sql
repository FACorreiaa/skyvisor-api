alter table trips add column owner_subject text;

update trips t
set owner_subject = coalesce(
    (
        select i.subject
        from identities i
        where i.account_id = t.account_id
        order by i.created_at, i.subject
        limit 1
    ),
    t.account_id::text
);

alter table trips alter column owner_subject set not null;
alter table trips add constraint trips_owner_subject_not_blank check (btrim(owner_subject) <> '');

create index trips_owner_created_idx
    on trips (owner_subject, created_at desc, id desc);

alter table trips drop column account_id;

drop table identities;
drop table accounts;
