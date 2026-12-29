ALTER TABLE documents ADD COLUMN edit_version bigint NOT NULL DEFAULT 1;
CREATE UNLOGGED TABLE document_edits (
    document_id uuid PRIMARY KEY REFERENCES documents(id) ON DELETE CASCADE,
    user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    session_key text NOT NULL,
    started_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    expires_at timestamptz NOT NULL DEFAULT clock_timestamp() + interval '60 seconds'
);
