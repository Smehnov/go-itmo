CREATE TYPE order_status AS ENUM ('new', 'processing', 'completed', 'cancelled');

CREATE TABLE orders (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    total_price bigint NOT NULL CHECK (total_price > 0),
    status order_status NOT NULL,
    created_at timestamptz NOT NULL
);

CREATE TABLE order_items (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    order_id bigint NOT NULL REFERENCES orders(id),
    name text NOT NULL CHECK (btrim(name) <> ''),
    quantity bigint NOT NULL CHECK (quantity > 0),
    price bigint NOT NULL CHECK (price > 0)
);

CREATE INDEX order_items_order_id_idx ON order_items (order_id, id);

CREATE TABLE status_history (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    order_id bigint NOT NULL REFERENCES orders(id),
    status order_status NOT NULL,
    changed_at timestamptz NOT NULL
);

CREATE INDEX status_history_order_id_idx ON status_history (order_id, id);
