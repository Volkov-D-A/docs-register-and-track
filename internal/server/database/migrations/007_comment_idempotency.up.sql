ALTER TABLE document_comments
    ADD COLUMN idempotency_key UUID,
    ADD CONSTRAINT document_comments_request UNIQUE (document_id, author_id, idempotency_key);
