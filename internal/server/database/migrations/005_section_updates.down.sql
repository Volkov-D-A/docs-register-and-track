DROP TRIGGER section_user_changed ON users;
DROP TRIGGER section_user ON users;
CREATE TRIGGER section_user AFTER INSERT OR UPDATE OF department_id,is_active ON users
FOR EACH ROW EXECUTE FUNCTION section_user_dirty();
ALTER TABLE section_state DROP COLUMN revision;
