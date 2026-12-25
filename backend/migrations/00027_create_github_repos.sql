-- +goose Up
CREATE TABLE github_repos (
    id                  uuid PRIMARY KEY DEFAULT uuidv7(),
    user_id             uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    -- GitHub's own ID, which survives a new name.
    github_id           bigint NOT NULL,
    full_name           text NOT NULL,
    description         text NOT NULL DEFAULT '',
    language            text,
    url                 text NOT NULL,
    private             boolean NOT NULL,
    pushed_at           timestamptz,
    portfolio_candidate boolean NOT NULL DEFAULT false,
    -- The user's choice. While it is null, public repositories are in the timeline
    -- and private ones are not.
    in_timeline         boolean,
    -- The pushed_at up to which the commits have been counted.
    counted_pushed_at   timestamptz,
    -- Set while GitHub no longer lists the repository.
    missing_since       timestamptz,
    created_at          timestamptz NOT NULL DEFAULT now(),
    updated_at          timestamptz NOT NULL DEFAULT now(),
    UNIQUE (id, user_id),
    UNIQUE (user_id, github_id)
);

-- The user's own commits per repository and day. The day is the user's, which starts at 03:00.
CREATE TABLE github_commit_days (
    repo_id        uuid NOT NULL,
    user_id        uuid NOT NULL,
    day            date NOT NULL,
    -- Zero when a correction left none.
    commits        integer NOT NULL CHECK (commits >= 0),
    last_commit_at timestamptz NOT NULL,
    created_at     timestamptz NOT NULL DEFAULT now(),
    updated_at     timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (repo_id, day),
    FOREIGN KEY (repo_id, user_id) REFERENCES github_repos (id, user_id) ON DELETE CASCADE
);

CREATE INDEX github_commit_days_user_idx ON github_commit_days (user_id, repo_id, day);

-- +goose Down
DROP TABLE github_commit_days;
DROP TABLE github_repos;
