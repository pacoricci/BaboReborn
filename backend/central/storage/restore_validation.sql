-- Deparse each schema with its own tables and sequences visible, so defaults
-- and foreign keys can be compared independently of the namespace name.
CREATE FUNCTION pg_temp.central_contract(ns regnamespace)
RETURNS TABLE (relation name, property text, definition jsonb)
LANGUAGE plpgsql SET search_path TO pg_catalog AS $contract$
BEGIN
  PERFORM set_config('search_path', format('%s, pg_catalog, pg_temp', ns), true);
  RETURN QUERY
    SELECT t.relname, 'columns'::text,
           jsonb_agg(jsonb_build_array(a.attname, a.atttypid, a.atttypmod, a.attnotnull,
                       a.attidentity, a.attgenerated, pg_get_expr(d.adbin, d.adrelid)) ORDER BY a.attnum)
    FROM pg_class t JOIN pg_attribute a ON a.attrelid = t.oid
    LEFT JOIN pg_attrdef d ON d.adrelid = t.oid AND d.adnum = a.attnum
    WHERE t.relnamespace = ns AND t.relkind = 'r' AND a.attnum > 0 AND NOT a.attisdropped
    GROUP BY t.oid, t.relname
    UNION ALL
    SELECT t.relname, 'constraint', to_jsonb(pg_get_constraintdef(c.oid))
    FROM pg_class t JOIN pg_constraint c ON c.conrelid = t.oid
    WHERE t.relnamespace = ns
    UNION ALL
    SELECT t.relname, 'index', jsonb_build_array(i.indexrelid::regclass::text, i.indisunique,
             substring(pg_get_indexdef(i.indexrelid) FROM ' USING (.*)'))
    FROM pg_class t JOIN pg_index i ON i.indrelid = t.oid
    WHERE t.relnamespace = ns AND i.indisvalid;
END $contract$;

DO $validate$
BEGIN
  IF EXISTS (
    WITH expected AS (SELECT * FROM pg_temp.central_contract(pg_my_temp_schema()::regnamespace)),
         actual AS (SELECT * FROM pg_temp.central_contract('public') WHERE relation IN (SELECT relation FROM expected))
    (TABLE expected EXCEPT ALL TABLE actual)
    UNION ALL
    (SELECT * FROM actual WHERE property = 'constraint' OR (property = 'index' AND definition->1 = 'true'::jsonb)
     EXCEPT ALL TABLE expected)
  ) THEN
    RAISE EXCEPTION 'restored schema differs from central migrations';
  END IF;
END $validate$;
COMMIT;
