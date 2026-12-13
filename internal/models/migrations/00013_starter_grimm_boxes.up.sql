-- +goose Up
-- One free classic Grimm box for every player, so existing players can go on
-- a hunt. The column list is the loot_boxes model's own columns: id,
-- created_at, updated_at, player_id, type, card_type_id.

INSERT INTO "loot_boxes" ("id", "created_at", "updated_at", "player_id", "type")
SELECT gen_random_uuid(), now(), now(), "id", 'classic_grimm'
FROM "players";
