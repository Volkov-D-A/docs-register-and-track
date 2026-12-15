DROP TRIGGER section_executor ON deadline_executors;
DROP TRIGGER section_department ON department_nomenclature;
DROP TRIGGER section_permission ON document_permissions;
DROP TRIGGER section_user ON users;
DROP TRIGGER section_control ON document_deadline_controls;
DROP TRIGGER section_link ON document_links;
DROP TRIGGER section_document ON documents;
DROP FUNCTION section_document_dirty(), section_user_dirty();
DROP TABLE section_queue, section_jobs, section_members, section_state;
