create table trip_flights (
    trip_id uuid not null references trips (id) on delete cascade,
    position smallint not null,
    flight_number varchar(8) not null,
    primary key (trip_id, position),
    constraint trip_flights_position_range check (position between 0 and 19),
    constraint trip_flights_number_format check (flight_number ~ '^[A-Z0-9]{2,3}[0-9]{1,4}[A-Z]?$')
);

insert into trip_flights (trip_id, position, flight_number)
select trip_id, position, flight_number from trip_segments;

drop table trip_segments;
