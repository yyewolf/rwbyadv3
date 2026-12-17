-- +goose Up
-- EV is now stored as integer hundredths ("centi-EV"): the existing integer
-- values scale by 100 (EV 3 becomes 300), so every consumer reads the same
-- columns as two-decimal EV. No schema change.

UPDATE "cards" SET "effort_value" = "effort_value" * 100;
UPDATE "card_upgrade_sessions" SET "start_ev" = "start_ev" * 100, "unbanked" = "unbanked" * 100;
