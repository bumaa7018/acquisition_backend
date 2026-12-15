-- «нийслэл», «Нийслэлийн төсөв» гэж бичсэн санхүүгийн эх үүсвэрийг «Нийслэл» болгож нэгтгэнэ.
--
-- 1) ТУРШИЛТ (анхдагч — юу ч хадгалахгүй, зөвхөн үр дүнг харуулна):
--      psql "$DSN" -f scripts/merge_capital_funding_sources.sql
-- 2) ХАДГАЛАХ:
--      psql "$DSN" -v apply=1 -f scripts/merge_capital_funding_sources.sql
--
-- Импортын засвар (canonicalFunding) deploy хийсний ДАРАА ажиллуулна — эс бөгөөс
-- дараагийн импорт хуучин бичлэгийг дахин үүсгэнэ. Давтан ажиллуулахад аюулгүй.
--
-- • Зөвхөн БҮТЭН таарсан бичлэгийг солино («Улс, нийслэлийн төсөв, …» хэвээр).
-- • Нэг чөлөөлөлтөд «Нийслэл» аль хэдийн байвал холбоос, нэгж талбарыг түүн рүү
--   шилжүүлж, давхардсан мөрийг устгана. Захирамжийн нийт дүн өөрчлөгдвөл ЗОГСОНО.
-- • Хадгалахад өмнөх мөрүүд backup_capital_funding схемд хуулагдана.

\set ON_ERROR_STOP on
BEGIN;

LOCK TABLE funding_sources, decision_draft_funding_source, decision_draft_parcel
    IN SHARE ROW EXCLUSIVE MODE;

CREATE FUNCTION pg_temp.canon(v text) RETURNS text LANGUAGE sql IMMUTABLE AS $$
    SELECT CASE WHEN lower(btrim(regexp_replace(replace(v, chr(160), ' '), '\s+', ' ', 'g')))
                     IN ('нийслэл', 'нийслэлийн төсөв')
                THEN 'Нийслэл' ELSE v END
$$;

\echo '── ӨМНӨ ──'
SELECT fs.source_type, count(DISTINCT fs.id) AS sources, count(l.id) AS links, sum(l.amount) AS amount
  FROM funding_sources fs LEFT JOIN decision_draft_funding_source l ON l.funding_source_id = fs.id
 GROUP BY 1 ORDER BY 1;

CREATE TEMP TABLE totals_before ON COMMIT DROP AS
SELECT decision_draft_id, sum(amount) AS amount FROM decision_draft_funding_source GROUP BY 1;

-- Засах мөрүүд
CREATE TEMP TABLE variant ON COMMIT DROP AS
SELECT id FROM funding_sources
 WHERE pg_temp.canon(organization_name) <> organization_name
    OR pg_temp.canon(source_type) <> source_type;

-- Нэг чөлөөлөлтийн давхардал: зөв бичигдсэн нь (байхгүй бол хамгийн эхнийх) үлдэнэ.
-- Чөлөөлөлтгүй (бие даасан) мөрийг нэгтгэхгүй, зөвхөн нэрийг нь засна.
CREATE TEMP TABLE source_map ON COMMIT DROP AS
SELECT id AS old_id, keep_id FROM (
    SELECT fs.id, (v.id IS NOT NULL) AS is_variant,
           first_value(fs.id) OVER (
               PARTITION BY fs.acquisition_id, pg_temp.canon(fs.organization_name),
                            pg_temp.canon(fs.source_type), fs.currency
               ORDER BY (v.id IS NOT NULL), fs.created_at, fs.id) AS keep_id
      FROM funding_sources fs LEFT JOIN variant v ON v.id = fs.id
     WHERE fs.acquisition_id IS NOT NULL
) x WHERE is_variant AND id <> keep_id;

-- Эх үүсвэр нэгдэхэд (захирамж, эх үүсвэр, он) давхцах холбоосууд
CREATE TEMP TABLE link_map ON COMMIT DROP AS
SELECT id AS old_id, keep_id FROM (
    SELECT l.id, first_value(l.id) OVER (
               PARTITION BY l.decision_draft_id, COALESCE(m.keep_id, l.funding_source_id), l.year
               ORDER BY (m.old_id IS NOT NULL), l.created_at, l.id) AS keep_id
      FROM decision_draft_funding_source l LEFT JOIN source_map m ON m.old_id = l.funding_source_id
) x WHERE id <> keep_id;

CREATE TEMP TABLE acq_text ON COMMIT DROP AS
SELECT la.id, la.funding_source AS old_text, n.new_text
  FROM land_acquisition la
 CROSS JOIN LATERAL (
    SELECT string_agg(t, '; ' ORDER BY ord) AS new_text FROM (
        SELECT pg_temp.canon(p) AS t, min(o) AS ord
          FROM unnest(string_to_array(la.funding_source, '; ')) WITH ORDINALITY AS u(p, o)
         GROUP BY 1) y) n
 WHERE EXISTS (SELECT 1 FROM unnest(string_to_array(la.funding_source, '; ')) p WHERE pg_temp.canon(p) <> p);

-- Нөөц
CREATE SCHEMA IF NOT EXISTS backup_capital_funding;
SELECT to_char(clock_timestamp(), 'YYYYMMDD_HH24MISS') AS ts \gset
CREATE TABLE backup_capital_funding.sources_:ts AS
    SELECT * FROM funding_sources
     WHERE id IN (SELECT id FROM variant UNION SELECT keep_id FROM source_map);
CREATE TABLE backup_capital_funding.links_:ts AS
    SELECT * FROM decision_draft_funding_source
     WHERE funding_source_id IN (SELECT id FROM variant UNION SELECT keep_id FROM source_map);
CREATE TABLE backup_capital_funding.parcels_:ts AS
    SELECT id, funding_link_id FROM decision_draft_parcel
     WHERE funding_link_id IN (SELECT old_id FROM link_map);
CREATE TABLE backup_capital_funding.acquisitions_:ts AS
    SELECT id, old_text AS funding_source FROM acq_text;
CREATE TABLE backup_capital_funding.owned_:ts AS
    SELECT * FROM legacy_import_stage.owned
     WHERE ref_id IN (SELECT old_id FROM source_map UNION SELECT old_id FROM link_map);

-- 1. Давхцсан холбоосыг нэгтгэнэ
UPDATE decision_draft_parcel p SET funding_link_id = m.keep_id
  FROM link_map m WHERE p.funding_link_id = m.old_id;
UPDATE decision_draft_funding_source l SET amount = l.amount + s.amount
  FROM (SELECT m.keep_id, sum(o.amount) AS amount
          FROM link_map m JOIN decision_draft_funding_source o ON o.id = m.old_id GROUP BY 1) s
 WHERE l.id = s.keep_id;
DELETE FROM decision_draft_funding_source WHERE id IN (SELECT old_id FROM link_map);

-- 2. Давхардсан эх үүсвэрийг нэгтгэнэ
UPDATE decision_draft_funding_source l SET funding_source_id = m.keep_id
  FROM source_map m WHERE l.funding_source_id = m.old_id;
UPDATE funding_sources f SET amount = COALESCE(f.amount, 0) + s.amount
  FROM (SELECT m.keep_id, sum(o.amount) AS amount
          FROM source_map m JOIN funding_sources o ON o.id = m.old_id GROUP BY 1) s
 WHERE f.id = s.keep_id AND s.amount IS NOT NULL;
DELETE FROM funding_sources WHERE id IN (SELECT old_id FROM source_map);

-- 3. Импортын «Устгах» бүртгэл: үлдсэн мөр нь мөн импортынх бол хамтран эзэмшинэ
INSERT INTO legacy_import_stage.owned (session_id, kind, ref_id, label)
SELECT DISTINCT ON (o.session_id, o.kind, m.keep_id) o.session_id, o.kind, m.keep_id, o.label
  FROM legacy_import_stage.owned o
  JOIN (SELECT 'funding_source' AS kind, * FROM source_map
        UNION ALL SELECT 'funding_link', * FROM link_map) m ON m.old_id = o.ref_id AND m.kind = o.kind
 WHERE EXISTS (SELECT 1 FROM legacy_import_stage.owned k WHERE k.kind = o.kind AND k.ref_id = m.keep_id)
 ORDER BY o.session_id, o.kind, m.keep_id, o.label
ON CONFLICT DO NOTHING;
DELETE FROM legacy_import_stage.owned o
 WHERE (o.kind = 'funding_source' AND o.ref_id IN (SELECT old_id FROM source_map))
    OR (o.kind = 'funding_link' AND o.ref_id IN (SELECT old_id FROM link_map));

-- 4. Нэрийг засна
UPDATE funding_sources SET organization_name = pg_temp.canon(organization_name),
                           source_type = pg_temp.canon(source_type)
 WHERE id IN (SELECT id FROM variant);
UPDATE land_acquisition la SET funding_source = a.new_text FROM acq_text a WHERE la.id = a.id;

-- Шалгалт
DO $$
BEGIN
    IF EXISTS (
        SELECT 1 FROM totals_before b
          FULL JOIN (SELECT decision_draft_id, sum(amount) AS amount
                       FROM decision_draft_funding_source GROUP BY 1) a USING (decision_draft_id)
         WHERE a.amount IS DISTINCT FROM b.amount) THEN
        RAISE EXCEPTION 'Захирамжийн санхүүжилтийн дүн өөрчлөгдсөн — зогсоов';
    END IF;
    IF EXISTS (SELECT 1 FROM funding_sources
                WHERE pg_temp.canon(organization_name) <> organization_name
                   OR pg_temp.canon(source_type) <> source_type) THEN
        RAISE EXCEPTION 'Хуучин бичлэг үлдсэн — зогсоов';
    END IF;
END $$;

\echo '── ДАРАА ──'
SELECT fs.source_type, count(DISTINCT fs.id) AS sources, count(l.id) AS links, sum(l.amount) AS amount
  FROM funding_sources fs LEFT JOIN decision_draft_funding_source l ON l.funding_source_id = fs.id
 GROUP BY 1 ORDER BY 1;
SELECT (SELECT count(*) FROM variant) AS "зассан/нэгтгэсэн эх үүсвэр",
       (SELECT count(*) FROM source_map) AS "үүнээс давхардсан",
       (SELECT count(*) FROM link_map) AS "нэгтгэсэн холбоос",
       (SELECT count(*) FROM acq_text) AS "зассан чөлөөлөлтийн бичвэр";

\if :{?apply}
COMMIT;
\echo 'ХАДГАЛЛАА. Нөөц: backup_capital_funding схем.'
\else
ROLLBACK;
\echo 'ТУРШИЛТ — юу ч хадгалаагүй. Хадгалах бол: -v apply=1'
\endif
