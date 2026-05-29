SELECT 'CREATE DATABASE echo'
WHERE NOT EXISTS (
    SELECT FROM pg_database WHERE datname = 'echo'
)\gexec

\connect echo

CREATE EXTENSION IF NOT EXISTS vector;
