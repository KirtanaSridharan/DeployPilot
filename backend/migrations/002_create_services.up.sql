CREATE TABLE services (
    id          SERIAL PRIMARY KEY,
    name        VARCHAR(255) NOT NULL,
    repo_url    VARCHAR(500),
    environment VARCHAR(50) NOT NULL DEFAULT 'staging',
    status      VARCHAR(50) NOT NULL DEFAULT 'inactive',
    created_at  TIMESTAMP DEFAULT NOW(),
    updated_at  TIMESTAMP DEFAULT NOW()
);
