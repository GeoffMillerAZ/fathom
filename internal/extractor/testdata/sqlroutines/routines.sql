-- Hand-written for LP2-136. CREATE FUNCTION in_comment() is not a routine.
/* /* nested */ CREATE FUNCTION in_block() */
CREATE FUNCTION touch() RETURNS void AS $$ SELECT 1; $$ LANGUAGE sql;
CREATE OR REPLACE FUNCTION flag(a int DEFAULT 1) RETURNS bool LANGUAGE sql AS 'select true';
CREATE FUNCTION listing() RETURNS TABLE (id int, n text)
    AS $body$ SELECT 1, 'CREATE FUNCTION in_string()'; $body$ LANGUAGE sql;
CREATE PROCEDURE app.archive(d date) LANGUAGE plpgsql AS $$ BEGIN NULL; END $$;
CREATE
  FUNCTION "Sch"."Mixed Case"() RETURNS int LANGUAGE sql RETURN 1;
CREATE PROCEDURE atomic_body() LANGUAGE sql
BEGIN ATOMIC
  SELECT CASE WHEN true THEN 1 END;
END;
DO $$ BEGIN CREATE FUNCTION in_do() RETURNS int LANGUAGE sql AS '1'; END $$;
GRANT CREATE ON SCHEMA app TO PUBLIC;
CREATE TRIGGER t AFTER INSERT ON app.x FOR EACH ROW EXECUTE FUNCTION touch();
create function Upper_Name (x text) returns setof app.x language sql as 'select 1';
