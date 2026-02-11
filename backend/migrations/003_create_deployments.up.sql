CREATE TABLE deployments (
    id            SERIAL PRIMARY KEY,
    service_id    INTEGER NOT NULL REFERENCES services(id) ON DELETE CASCADE,
    triggered_by  INTEGER NOT NULL REFERENCES users(id),
    status        VARCHAR(50) NOT NULL DEFAULT 'pending',
    version       VARCHAR(100),
    started_at    TIMESTAMP DEFAULT NOW(),
    finished_at   TIMESTAMP
);

CREATE INDEX idx_deployments_service ON deployments(service_id);
CREATE INDEX idx_deployments_status ON deployments(status);
