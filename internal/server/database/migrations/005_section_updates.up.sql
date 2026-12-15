ALTER TABLE section_state ADD COLUMN revision bigint NOT NULL DEFAULT 1;
DROP TRIGGER section_user ON users;
CREATE TRIGGER section_user AFTER INSERT ON users
FOR EACH ROW EXECUTE FUNCTION section_user_dirty();
CREATE TRIGGER section_user_changed AFTER UPDATE OF department_id,is_active ON users
FOR EACH ROW WHEN (OLD.department_id IS DISTINCT FROM NEW.department_id OR OLD.is_active IS DISTINCT FROM NEW.is_active)
EXECUTE FUNCTION section_user_dirty();
