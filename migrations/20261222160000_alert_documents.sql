-- SPDX-FileCopyrightText: 2026 Erik Axel Broberg
-- SPDX-License-Identifier: AGPL-3.0-only

-- +goose Up
ALTER TABLE alerts ADD COLUMN target_block text CHECK (char_length(target_block) BETWEEN 1 AND 100);
ALTER TABLE alerts DROP CONSTRAINT alerts_target_kind_check;
ALTER TABLE alerts ADD CONSTRAINT alerts_target_kind_check
    CHECK (target_kind IN ('question', 'document'));
ALTER TABLE alerts ADD CONSTRAINT alerts_target_block_required
    CHECK ((target_kind = 'document') = (target_block IS NOT NULL));

-- +goose Down
DELETE FROM alerts WHERE target_kind = 'document';
ALTER TABLE alerts DROP CONSTRAINT alerts_target_block_required;
ALTER TABLE alerts DROP CONSTRAINT alerts_target_kind_check;
ALTER TABLE alerts ADD CONSTRAINT alerts_target_kind_check CHECK (target_kind IN ('question'));
ALTER TABLE alerts DROP COLUMN target_block;
