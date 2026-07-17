create table trips (
    id uuid primary key,
    owner_subject text not null,
    name varchar(120) not null,
    starts_at timestamptz,
    created_at timestamptz not null,
    constraint trips_owner_subject_not_blank check (btrim(owner_subject) <> ''),
    constraint trips_name_not_blank check (btrim(name) <> '')
);

create index trips_owner_created_idx
    on trips (owner_subject, created_at desc, id desc);

create table trip_flights (
    trip_id uuid not null references trips (id) on delete cascade,
    position smallint not null,
    flight_number varchar(8) not null,
    primary key (trip_id, position),
    constraint trip_flights_position_range check (position between 0 and 19),
    constraint trip_flights_number_format check (flight_number ~ '^[A-Z0-9]{2,3}[0-9]{1,4}[A-Z]?$')
);
