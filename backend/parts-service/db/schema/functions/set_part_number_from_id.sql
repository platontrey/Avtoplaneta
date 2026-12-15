--
-- Name: set_part_number_from_id(); Type: FUNCTION; Schema: -; Owner: -
--

CREATE OR REPLACE FUNCTION set_part_number_from_id()
RETURNS trigger
LANGUAGE plpgsql
VOLATILE
AS $$
BEGIN
    IF TG_OP = 'INSERT' THEN
        IF NEW.id IS NULL OR NEW.id = 0 THEN
            NEW.id := nextval('parts_id_seq');
        END IF;
    END IF;
    -- Номер детали всегда равен ID детали в базе данных
    NEW.number := NEW.id::text;
    RETURN NEW;
END;
$$;
