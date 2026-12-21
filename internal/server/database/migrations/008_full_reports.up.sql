ALTER TABLE user_system_permissions DROP CONSTRAINT user_system_permissions_permission_check,
    ADD CONSTRAINT user_system_permissions_permission_check CHECK (permission IN ('admin', 'references', 'full_statistics', 'full_reports'));
