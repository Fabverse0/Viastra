-- +goose Up
ALTER TABLE integrations
    DROP CONSTRAINT integrations_refused_reason_check,
    ADD CONSTRAINT integrations_refused_reason_check CHECK (refused_reason IN (
        'token_refused', 'missing_permission', 'service_blocked',
        'repository_public', 'repository_not_found', 'folder_taken', 'folder_too_large', 'branch_refused'
    ));

-- +goose Down
UPDATE integrations SET refused_reason = 'missing_permission'
WHERE refused_reason IN ('repository_public', 'repository_not_found', 'folder_taken', 'folder_too_large', 'branch_refused');

ALTER TABLE integrations
    DROP CONSTRAINT integrations_refused_reason_check,
    ADD CONSTRAINT integrations_refused_reason_check
        CHECK (refused_reason IN ('token_refused', 'missing_permission', 'service_blocked'));
