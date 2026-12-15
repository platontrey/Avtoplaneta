--
-- Name: messages_search_vector_trigger(); Type: FUNCTION; Schema: -; Owner: -
--

CREATE OR REPLACE FUNCTION messages_search_vector_trigger()
RETURNS trigger
LANGUAGE plpgsql
VOLATILE
AS $$
BEGIN
  new.search_vector := to_tsvector('russian', COALESCE(new.content, ''));
  RETURN new;
END;
$$;
