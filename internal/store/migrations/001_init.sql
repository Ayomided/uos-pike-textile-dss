CREATE TABLE users (
    id   INTEGER PRIMARY KEY,
    name TEXT NOT NULL,
    role TEXT NOT NULL CHECK (role IN ('designer', 'planner', 'manager'))
);

CREATE TABLE rule_sets (
    version          TEXT PRIMARY KEY,
    status           TEXT NOT NULL CHECK (status IN ('draft', 'published', 'retired')),
    effective_from   TEXT NOT NULL,
    constraints_json TEXT NOT NULL,
    costing_json     TEXT NOT NULL,
    capacity_json    TEXT NOT NULL,
    calendar_json    TEXT NOT NULL,
    created_at       TEXT NOT NULL,
    created_by       TEXT NOT NULL,
    published_at     TEXT NOT NULL DEFAULT ''
);

CREATE TABLE audit (
    id      INTEGER PRIMARY KEY AUTOINCREMENT,
    at      TEXT NOT NULL,
    actor   TEXT NOT NULL,
    action  TEXT NOT NULL,
    subject TEXT NOT NULL,
    detail  TEXT NOT NULL
);

CREATE TABLE quotes (
    id                 INTEGER PRIMARY KEY AUTOINCREMENT,
    seq                INTEGER NOT NULL,
    revision           INTEGER NOT NULL DEFAULT 1,
    ref                TEXT NOT NULL,
    status             TEXT NOT NULL CHECK (status IN ('draft', 'issued', 'accepted', 'rejected', 'expired')),
    client             TEXT NOT NULL DEFAULT '',
    contact            TEXT NOT NULL DEFAULT '',
    contact_address    TEXT NOT NULL DEFAULT '',
    delivery_address   TEXT NOT NULL DEFAULT '',
    notes              TEXT NOT NULL DEFAULT '',
    designer_id        INTEGER NOT NULL REFERENCES users (id),
    expected_date      TEXT NOT NULL DEFAULT '',
    estimated_date     TEXT NOT NULL DEFAULT '',
    spec_json          TEXT NOT NULL,
    rule_version       TEXT NOT NULL REFERENCES rule_sets (version),
    selected           TEXT NOT NULL DEFAULT '',
    approved_by        TEXT NOT NULL DEFAULT '',
    approved_at        TEXT NOT NULL DEFAULT '',
    issued_at          TEXT NOT NULL DEFAULT '',
    valid_until        TEXT NOT NULL DEFAULT '',
    issued_spec_json   TEXT NOT NULL DEFAULT '',
    issued_result_json TEXT NOT NULL DEFAULT '',
    base_cost          INTEGER NOT NULL DEFAULT 0,
    total              INTEGER NOT NULL DEFAULT 0,
    superseded_by      INTEGER NOT NULL DEFAULT 0,
    created_at         TEXT NOT NULL,
    updated_at         TEXT NOT NULL,
    UNIQUE (seq, revision)
);

CREATE INDEX quotes_status ON quotes (status);
CREATE INDEX quotes_ref ON quotes (ref);
