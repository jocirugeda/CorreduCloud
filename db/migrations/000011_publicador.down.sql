BEGIN;

CREATE OR REPLACE FUNCTION set_actualizado_en() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    IF TG_OP = 'INSERT' THEN
        NEW.actualizado_en := clock_timestamp();
    ELSIF ROW(NEW.*) IS DISTINCT FROM ROW(OLD.*) THEN
        NEW.actualizado_en := clock_timestamp();
    END IF;
    RETURN NEW;
END;
$$;

DELETE FROM outbox WHERE agregado = 'FICHERO';
ALTER TABLE outbox DROP CONSTRAINT outbox_agregado_ck;
ALTER TABLE outbox ADD CONSTRAINT outbox_agregado_ck
    CHECK (agregado IN ('CLIENTE', 'POLIZA', 'RECIBO', 'SINIESTRO'));

-- Los informes de ingesta no tienen otro vínculo.
DELETE FROM documento_etiqueta de
 USING documento d
 WHERE de.documento_id = d.id
   AND num_nonnulls(d.cliente_id, d.poliza_id, d.siniestro_id) = 0;
DELETE FROM documento WHERE num_nonnulls(cliente_id, poliza_id, siniestro_id) = 0;

ALTER TABLE documento DROP CONSTRAINT documento_tipo_ck;
ALTER TABLE documento ADD CONSTRAINT documento_tipo_ck CHECK (tipo IN
    ('FICHA', 'CONDICIONADO', 'RECIBO', 'PARTE', 'IDENTIFICACION', 'OTRO'));

ALTER TABLE documento DROP CONSTRAINT documento_vinculo_ck;
ALTER TABLE documento ADD CONSTRAINT documento_vinculo_ck
    CHECK (num_nonnulls(cliente_id, poliza_id, siniestro_id) >= 1);

DROP INDEX documento_agregado_uk;
ALTER TABLE documento
    DROP COLUMN agregado_id,
    DROP COLUMN agregado;

COMMIT;
