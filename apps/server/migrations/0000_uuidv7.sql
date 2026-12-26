-- Production runs PostgreSQL 17, which has no uuidv7(). On 18 and later the built-in one is
-- found first and this file changes nothing.
DO $migration$
BEGIN
    IF to_regprocedure('pg_catalog.uuidv7()') IS NULL THEN
        -- 48 bits of milliseconds, 12 bits of the fraction below, then the random part of a
        -- version 4 UUID, which already has the right variant.
        CREATE FUNCTION uuidv7() RETURNS uuid LANGUAGE sql VOLATILE PARALLEL SAFE AS $body$
            SELECT encode(
                substring(int8send(us / 1000) FROM 3)
                || int2send((28672 + (us % 1000) * 4096 / 1000)::int2)
                || substring(uuid_send(gen_random_uuid()) FROM 9), 'hex')::uuid
            FROM (SELECT (extract(epoch FROM clock_timestamp()) * 1000000)::int8 AS us) AS clock
        $body$;
    END IF;
END
$migration$;
