-- Onboarding: an invite can make the new member an administrator.

-- +goose Up
ALTER TABLE invites ADD COLUMN admin boolean NOT NULL DEFAULT false;

-- +goose Down
ALTER TABLE invites DROP COLUMN admin;
