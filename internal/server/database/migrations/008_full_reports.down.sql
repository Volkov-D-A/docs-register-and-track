SET CONSTRAINTS ALL IMMEDIATE;
DELETE FROM user_system_permissions WHERE permission='full_reports' AND NOT is_allowed;
ALTER TABLE user_system_permissions DROP CONSTRAINT user_system_permissions_permission_check,
    ADD CONSTRAINT user_system_permissions_permission_check CHECK (permission IN ('admin', 'references', 'full_statistics'));
