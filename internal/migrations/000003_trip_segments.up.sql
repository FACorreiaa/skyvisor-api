-- Trips need a timeline, not just flight numbers: airports, times, booking
-- references, and traveler notes per segment.
create table trip_segments (
    trip_id uuid not null references trips (id) on delete cascade,
    position smallint not null,
    flight_number varchar(8) not null,
    departure_iata varchar(3),
    arrival_iata varchar(3),
    departs_at timestamptz,
    arrives_at timestamptz,
    booking_reference varchar(32),
    notes varchar(500),
    primary key (trip_id, position),
    constraint trip_segments_position_range check (position between 0 and 19),
    constraint trip_segments_number_format check (flight_number ~ '^[A-Z0-9]{2,3}[0-9]{1,4}[A-Z]?$'),
    constraint trip_segments_departure_iata_format check (departure_iata is null or departure_iata ~ '^[A-Z]{3}$'),
    constraint trip_segments_arrival_iata_format check (arrival_iata is null or arrival_iata ~ '^[A-Z]{3}$'),
    constraint trip_segments_time_order check (
        departs_at is null or arrives_at is null or arrives_at > departs_at
    )
);

insert into trip_segments (trip_id, position, flight_number)
select trip_id, position, flight_number from trip_flights;

drop table trip_flights;
