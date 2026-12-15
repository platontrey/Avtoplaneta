--
-- Name: notify_auth_outbox_event(); Type: FUNCTION; Schema: -; Owner: -
--

CREATE OR REPLACE FUNCTION notify_auth_outbox_event()
RETURNS trigger
LANGUAGE plpgsql
VOLATILE
AS $$
BEGIN
    PERFORM pg_notify('auth_outbox_channel', NEW.id::text);
    RETURN NEW;
END;
$$;
