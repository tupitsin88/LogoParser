CREATE TABLE IF NOT EXISTS logs (
    id BIGSERIAL PRIMARY KEY,
    source_path TEXT NOT NULL,
    status TEXT NOT NULL,
    error_message TEXT NOT NULL DEFAULT '',
    nodes_count INTEGER NOT NULL DEFAULT 0,
    ports_count INTEGER NOT NULL DEFAULT 0,
    uploaded_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    parsed_at TIMESTAMPTZ,
    CONSTRAINT logs_status_check CHECK (status IN ('pending', 'parsed', 'failed'))
);

CREATE TABLE IF NOT EXISTS nodes (
    id BIGSERIAL PRIMARY KEY,
    log_id BIGINT NOT NULL REFERENCES logs(id) ON DELETE CASCADE,
    node_guid TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    node_type INTEGER NOT NULL DEFAULT 0,
    num_ports INTEGER NOT NULL DEFAULT 0,
    system_image_guid TEXT NOT NULL DEFAULT '',
    port_guid TEXT NOT NULL DEFAULT '',
    UNIQUE (log_id, node_guid),
    CONSTRAINT nodes_type_check CHECK (node_type IN (0, 1, 2))
);

CREATE TABLE IF NOT EXISTS ports (
    id BIGSERIAL PRIMARY KEY,
    log_id BIGINT NOT NULL REFERENCES logs(id) ON DELETE CASCADE,
    node_guid TEXT NOT NULL,
    port_guid TEXT NOT NULL DEFAULT '',
    port_num INTEGER NOT NULL,
    state TEXT NOT NULL DEFAULT '',
    physical_state TEXT NOT NULL DEFAULT '',
    link_speed_active TEXT NOT NULL DEFAULT '',
    link_width_active TEXT NOT NULL DEFAULT '',
    raw_fields JSONB NOT NULL DEFAULT '{}'::jsonb,
    UNIQUE (log_id, node_guid, port_num),
    FOREIGN KEY (log_id, node_guid) REFERENCES nodes(log_id, node_guid) ON DELETE CASCADE
);

CREATE TABLE IF NOT EXISTS nodes_info (
    id BIGSERIAL PRIMARY KEY,
    log_id BIGINT NOT NULL REFERENCES logs(id) ON DELETE CASCADE,
    node_guid TEXT NOT NULL,
    serial_number TEXT NOT NULL DEFAULT '',
    part_number TEXT NOT NULL DEFAULT '',
    revision TEXT NOT NULL DEFAULT '',
    product_name TEXT NOT NULL DEFAULT '',
    endianness INTEGER,
    enable_endianness_per_job INTEGER,
    reproducibility_disable INTEGER,
    raw_fields JSONB NOT NULL DEFAULT '{}'::jsonb,
    UNIQUE (log_id, node_guid),
    FOREIGN KEY (log_id, node_guid) REFERENCES nodes(log_id, node_guid) ON DELETE CASCADE
);

