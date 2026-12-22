-- +goose Up
-- Data only (L072): the reference list kinds and items of the calendar and privacy-notice modules, and the one
-- counter row. Source: docs/modules/calendar/data.md (list kind day_type), docs/modules/privacy-notice/data.md
-- (Settings objects: privacy_change_category; table privacy_notice_counter). Same style as 00009.
-- Settings parameters, processes, and templates come from the catalog code (plan T9), not from this file.
INSERT INTO "reference_list_kinds" ("kind") VALUES
    ('day_type'),
    ('privacy_change_category')
ON CONFLICT ("kind") DO NOTHING;

INSERT INTO "reference_list_items" ("kind", "code", "name", "sort_order", "active", "updated_at") VALUES
    ('day_type', 'HOLIDAY_NATIONAL', 'Libur Nasional', 10, true, now()),
    ('day_type', 'COLLECTIVE_LEAVE', 'Cuti Bersama', 20, true, now()),
    ('day_type', 'HOLIDAY_LOCAL', 'Libur Daerah', 30, true, now()),
    ('day_type', 'HOLIDAY_COMPANY', 'Libur Perusahaan', 40, true, now()),
    ('day_type', 'MALL_CLOSURE', 'Libur Mall', 50, true, now()),
    ('day_type', 'SUBSTITUTE_WORKDAY', 'Hari Kerja Pengganti', 60, true, now()),
    ('privacy_change_category', 'NEW_DATA_CATEGORY', 'Kategori data baru', 10, true, now()),
    ('privacy_change_category', 'NEW_PURPOSE', 'Tujuan pemrosesan baru', 20, true, now()),
    ('privacy_change_category', 'NEW_RECIPIENT', 'Penerima data baru', 30, true, now()),
    ('privacy_change_category', 'LONGER_RETENTION', 'Masa simpan lebih lama', 40, true, now()),
    ('privacy_change_category', 'NEW_COLLECT_METHOD', 'Cara pengumpulan data baru', 50, true, now()),
    ('privacy_change_category', 'WORDING_ONLY', 'Perubahan redaksi saja', 60, true, now()),
    ('privacy_change_category', 'CONTACT_UPDATE', 'Pembaruan kontak', 70, true, now())
ON CONFLICT ("kind", "code") DO NOTHING;

INSERT INTO "privacy_notice_counter" ("singleton", "last_no") VALUES (true, 0)
ON CONFLICT ("singleton") DO NOTHING;

-- +goose Down
DELETE FROM "privacy_notice_counter" WHERE "last_no" = 0;

-- Delete only the seeded items that no row references; keep a kind that still has an item.
DELETE FROM "reference_list_items" i
WHERE (i."kind", i."code") IN (
    ('day_type', 'HOLIDAY_NATIONAL'), ('day_type', 'COLLECTIVE_LEAVE'), ('day_type', 'HOLIDAY_LOCAL'),
    ('day_type', 'HOLIDAY_COMPANY'), ('day_type', 'MALL_CLOSURE'), ('day_type', 'SUBSTITUTE_WORKDAY'),
    ('privacy_change_category', 'NEW_DATA_CATEGORY'), ('privacy_change_category', 'NEW_PURPOSE'),
    ('privacy_change_category', 'NEW_RECIPIENT'), ('privacy_change_category', 'LONGER_RETENTION'),
    ('privacy_change_category', 'NEW_COLLECT_METHOD'), ('privacy_change_category', 'WORDING_ONLY'),
    ('privacy_change_category', 'CONTACT_UPDATE')
)
AND NOT EXISTS (SELECT 1 FROM "calendar_entries" e WHERE e."day_type_kind" = i."kind" AND e."day_type_id" = i."id")
AND NOT EXISTS (SELECT 1 FROM "calendar_change_items" c WHERE c."day_type_kind" = i."kind" AND c."day_type_id" = i."id")
AND NOT EXISTS (SELECT 1 FROM "privacy_notice_version_categories" v WHERE v."category_kind" = i."kind" AND v."category_id" = i."id");

DELETE FROM "reference_list_kinds" k
WHERE k."kind" IN ('day_type', 'privacy_change_category')
AND NOT EXISTS (SELECT 1 FROM "reference_list_items" i WHERE i."kind" = k."kind");
