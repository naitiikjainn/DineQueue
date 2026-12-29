-- One row per dining room. Lock this row before any change to seating.
CREATE TABLE IF NOT EXISTS rooms (
    id integer PRIMARY KEY
);
INSERT INTO rooms (id) VALUES (1) ON CONFLICT DO NOTHING;

CREATE TABLE IF NOT EXISTS dining_tables (
    id integer PRIMARY KEY,
    seats integer NOT NULL CHECK (seats BETWEEN 1 AND 12)
);
INSERT INTO dining_tables (id, seats) VALUES
    (1, 2), (2, 2), (3, 4), (4, 4), (5, 6), (6, 8)
ON CONFLICT DO NOTHING;

CREATE TABLE IF NOT EXISTS parties (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    name text NOT NULL CHECK (length(btrim(name)) BETWEEN 1 AND 60),
    size integer NOT NULL CHECK (size BETWEEN 1 AND 12),
    status text NOT NULL CHECK (status IN ('waiting', 'seated', 'completed', 'cancelled')),
    table_id integer REFERENCES dining_tables(id),
    arrived_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    seated_at timestamptz,
    closed_at timestamptz,
    request_key text UNIQUE,
    CHECK ((status IN ('seated','completed')) = (table_id IS NOT NULL)),
    CHECK ((table_id IS NULL) = (seated_at IS NULL)),
    CHECK ((status IN ('completed','cancelled')) = (closed_at IS NOT NULL))
);

-- Completed visits retain their table number for history.
CREATE UNIQUE INDEX IF NOT EXISTS one_active_party_per_table
    ON parties (table_id) WHERE status = 'seated';
CREATE INDEX IF NOT EXISTS waitlist_by_arrival
    ON parties (id) WHERE status = 'waiting';
