-- Promotions (issue #166): every push of content from files is recorded with
-- the changes it made (state before and after), so it can be rolled back.
-- Access grants are not part of the record.

-- +goose Up
CREATE TABLE content_promotions (
    id             uuid        PRIMARY KEY,
    created_at     timestamptz NOT NULL DEFAULT now(),
    -- Who approved the plan (free text from the operator); empty for a direct push.
    approved_by    text        NOT NULL DEFAULT '' CHECK (char_length(approved_by) <= 200),
    digest         text        NOT NULL,
    changes        jsonb       NOT NULL,
    rolled_back_at timestamptz
);

-- +goose Down
DROP TABLE content_promotions;
