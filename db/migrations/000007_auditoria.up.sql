-- PENDIENTES 2.5 · Auditoría (README 2.5, RGPD): autor y fecha de cada cambio
-- en las tablas con datos de clientes, pólizas y siniestros.
--
--   * Un trigger AFTER por fila guarda la acción y, en las actualizaciones,
--     solo los campos que cambian (datos_antes / datos_despues). Una
--     actualización sin cambios reales (reingesta) no genera registro.
--   * El autor se toma de la variable de sesión correducloud.autor, que la
--     aplicación fija en cada transacción con
--         SELECT set_config('correducloud.autor', 'ingesta:<fichero>', true);
--     y, si no está fijada, del usuario de la base de datos.
--   * Sin FK: el histórico sobrevive al borrado del registro. cliente_id
--     permite exportar o suprimir el rastro de un cliente (derechos ARSOPOL).
BEGIN;

CREATE TABLE auditoria (
    id             BIGINT       GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    tabla          VARCHAR(40)  NOT NULL,
    registro_id    TEXT,
    cliente_id     UUID,
    accion         VARCHAR(6)   NOT NULL,
    autor          VARCHAR(100) NOT NULL,
    fecha          TIMESTAMPTZ  NOT NULL DEFAULT clock_timestamp(),
    datos_antes    JSONB,
    datos_despues  JSONB,
    CONSTRAINT auditoria_accion_ck CHECK (accion IN ('INSERT', 'UPDATE', 'DELETE'))
);

CREATE INDEX auditoria_registro_idx ON auditoria (tabla, registro_id, fecha);
CREATE INDEX auditoria_cliente_idx ON auditoria (cliente_id, fecha) WHERE cliente_id IS NOT NULL;

CREATE FUNCTION auditar() RETURNS trigger
LANGUAGE plpgsql AS $$
DECLARE
    antes   jsonb := CASE WHEN TG_OP <> 'INSERT' THEN to_jsonb(OLD) END;
    despues jsonb := CASE WHEN TG_OP <> 'DELETE' THEN to_jsonb(NEW) END;
    fila    jsonb := coalesce(despues, antes);
    campo   text;
BEGIN
    IF TG_OP = 'UPDATE' THEN
        FOR campo IN SELECT jsonb_object_keys(fila) LOOP
            IF campo = 'actualizado_en' OR antes -> campo IS NOT DISTINCT FROM despues -> campo THEN
                antes := antes - campo;
                despues := despues - campo;
            END IF;
        END LOOP;
        IF despues = '{}'::jsonb THEN
            RETURN NULL;
        END IF;
    END IF;

    INSERT INTO auditoria (tabla, registro_id, cliente_id, accion, autor, datos_antes, datos_despues)
    VALUES (
        TG_TABLE_NAME,
        fila ->> 'id',
        (CASE WHEN TG_TABLE_NAME = 'cliente' THEN fila ->> 'id' ELSE fila ->> 'cliente_id' END)::uuid,
        TG_OP,
        left(coalesce(nullif(current_setting('correducloud.autor', true), ''), session_user), 100),
        antes,
        despues
    );
    RETURN NULL;
END;
$$;

CREATE TRIGGER cliente_auditar AFTER INSERT OR UPDATE OR DELETE ON cliente
    FOR EACH ROW EXECUTE FUNCTION auditar();
CREATE TRIGGER contacto_cliente_auditar AFTER INSERT OR UPDATE OR DELETE ON contacto_cliente
    FOR EACH ROW EXECUTE FUNCTION auditar();
CREATE TRIGGER comunicacion_auditar AFTER INSERT OR UPDATE OR DELETE ON comunicacion
    FOR EACH ROW EXECUTE FUNCTION auditar();
CREATE TRIGGER poliza_auditar AFTER INSERT OR UPDATE OR DELETE ON poliza
    FOR EACH ROW EXECUTE FUNCTION auditar();
CREATE TRIGGER poliza_interviniente_auditar AFTER INSERT OR UPDATE OR DELETE ON poliza_interviniente
    FOR EACH ROW EXECUTE FUNCTION auditar();
CREATE TRIGGER recibo_auditar AFTER INSERT OR UPDATE OR DELETE ON recibo
    FOR EACH ROW EXECUTE FUNCTION auditar();
CREATE TRIGGER siniestro_auditar AFTER INSERT OR UPDATE OR DELETE ON siniestro
    FOR EACH ROW EXECUTE FUNCTION auditar();
CREATE TRIGGER nota_siniestro_auditar AFTER INSERT OR UPDATE OR DELETE ON nota_siniestro
    FOR EACH ROW EXECUTE FUNCTION auditar();
CREATE TRIGGER documento_auditar AFTER INSERT OR UPDATE OR DELETE ON documento
    FOR EACH ROW EXECUTE FUNCTION auditar();

COMMIT;
