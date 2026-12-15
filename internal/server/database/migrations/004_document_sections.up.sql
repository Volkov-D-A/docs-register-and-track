-- Derived navigation state. Never consult this data to authorize a document.
CREATE TABLE section_state (
    user_id uuid PRIMARY KEY REFERENCES users ON DELETE CASCADE,
    counts jsonb NOT NULL DEFAULT '{}' CHECK (NOT jsonb_path_exists(counts, '$.* ? (@ < 0)')),
    last_full timestamptz NOT NULL
);
-- Keep old membership until the worker has accounted for deletions.
CREATE TABLE section_members (
    user_id uuid REFERENCES users ON DELETE CASCADE,
    document_id uuid,
    kind text NOT NULL,
    PRIMARY KEY (user_id, document_id)
);
CREATE INDEX section_members_document ON section_members(document_id);

CREATE TABLE section_jobs (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    actor uuid NOT NULL,
    actor_name text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    total int NOT NULL,
    done int NOT NULL DEFAULT 0
);
-- Append-only invalidations within the writer's transaction. The worker
-- consumes only rows visible in its snapshot, never a sequence watermark.
CREATE TABLE section_queue (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id uuid,
    document_id uuid,
    department_id uuid,
    job_id uuid REFERENCES section_jobs,
    retry_at timestamptz,
    CHECK (num_nonnulls(user_id,document_id,department_id)=1)
);
CREATE INDEX section_queue_user ON section_queue(user_id);
CREATE INDEX section_queue_department ON section_queue(department_id) WHERE department_id IS NOT NULL;
CREATE INDEX section_queue_job ON section_queue(job_id) WHERE job_id IS NOT NULL;
CREATE INDEX section_queue_documents ON section_queue(id) WHERE document_id IS NOT NULL;

CREATE FUNCTION section_document_dirty() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE ids uuid[];
BEGIN
    IF TG_TABLE_NAME='documents' THEN
        ids := ARRAY[OLD.id, NEW.id];
    ELSIF TG_TABLE_NAME='document_links' THEN
        ids := ARRAY[OLD.source_document_id, OLD.target_document_id, NEW.source_document_id, NEW.target_document_id];
    ELSE
        ids := ARRAY[OLD.document_id, NEW.document_id];
    END IF;
    INSERT INTO section_queue(document_id)
    SELECT DISTINCT id FROM unnest(ids) id WHERE id IS NOT NULL;
    RETURN NULL;
END $$;
CREATE TRIGGER section_document AFTER INSERT OR DELETE OR UPDATE OF kind,nomenclature_id ON documents
FOR EACH ROW EXECUTE FUNCTION section_document_dirty();
CREATE TRIGGER section_link AFTER INSERT OR DELETE OR UPDATE OF source_document_id,target_document_id ON document_links
FOR EACH ROW EXECUTE FUNCTION section_document_dirty();
CREATE TRIGGER section_control AFTER INSERT OR DELETE OR UPDATE OF document_id,executor_id,co_executor_ids,status ON document_deadline_controls
FOR EACH ROW EXECUTE FUNCTION section_document_dirty();

CREATE FUNCTION section_user_dirty() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE item jsonb;
BEGIN
    IF TG_TABLE_NAME='users' THEN
        INSERT INTO section_queue(user_id) VALUES(NEW.id);
        RETURN NULL;
    END IF;
    FOREACH item IN ARRAY ARRAY[to_jsonb(OLD),to_jsonb(NEW)] LOOP
        IF item IS NOT NULL THEN
            -- Resolve department membership after commit, including concurrent transfers.
            IF TG_TABLE_NAME='department_nomenclature' THEN
                INSERT INTO section_queue(department_id) VALUES((item->>'department_id')::uuid);
            ELSIF item->>'subject_type'='department' THEN
                INSERT INTO section_queue(department_id) SELECT id FROM departments WHERE id::text=item->>'subject_key';
            ELSE
                INSERT INTO section_queue(user_id) SELECT id FROM users
                WHERE id::text=coalesce(item->>'user_id',item->>'subject_key');
            END IF;
        END IF;
    END LOOP;
    RETURN NULL;
END $$;
CREATE TRIGGER section_user AFTER INSERT OR UPDATE OF department_id,is_active ON users
FOR EACH ROW EXECUTE FUNCTION section_user_dirty();
CREATE TRIGGER section_permission AFTER INSERT OR UPDATE OR DELETE ON document_permissions
FOR EACH ROW EXECUTE FUNCTION section_user_dirty();
CREATE TRIGGER section_department AFTER INSERT OR UPDATE OR DELETE ON department_nomenclature
FOR EACH ROW EXECUTE FUNCTION section_user_dirty();
CREATE TRIGGER section_executor AFTER UPDATE OF user_id ON deadline_executors
FOR EACH ROW EXECUTE FUNCTION section_user_dirty();
INSERT INTO section_queue(user_id) SELECT id FROM users;
