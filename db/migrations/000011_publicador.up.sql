-- Publicador del vault de Obsidian (PENDIENTES 3.7, ADR 0002).
--
-- * documento.agregado / agregado_id: la nota que el publicador genera para
--   cada agregado (ficha de cliente, póliza, recibo, siniestro, informe de
--   ingesta). Como mucho una por agregado: es la que se renombra o retira
--   cuando cambia su ruta.
-- * Los informes de ingesta (_EIAC/Informes) se publican desde la outbox con
--   el agregado FICHERO y no tienen cliente, póliza ni siniestro.
-- * vault_carpeta es un dato de la publicación, no de negocio: fijarla no
--   cambia actualizado_en, que el publicador escribe en la propiedad
--   `actualizado` de las notas (si cambiara, cada publicación alteraría la
--   nota en la siguiente).
BEGIN;

CREATE OR REPLACE FUNCTION set_actualizado_en() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    IF TG_OP = 'INSERT' THEN
        NEW.actualizado_en := clock_timestamp();
    ELSIF (to_jsonb(NEW) - 'actualizado_en' - 'vault_carpeta')
          IS DISTINCT FROM (to_jsonb(OLD) - 'actualizado_en' - 'vault_carpeta') THEN
        NEW.actualizado_en := clock_timestamp();
    END IF;
    RETURN NEW;
END;
$$;

ALTER TABLE documento
    ADD COLUMN agregado    VARCHAR(10),
    ADD COLUMN agregado_id UUID,
    ADD CONSTRAINT documento_agregado_ck
        CHECK (agregado IN ('CLIENTE', 'POLIZA', 'RECIBO', 'SINIESTRO', 'FICHERO')),
    ADD CONSTRAINT documento_agregado_par_ck
        CHECK ((agregado IS NULL) = (agregado_id IS NULL));

CREATE UNIQUE INDEX documento_agregado_uk ON documento (agregado, agregado_id)
    WHERE agregado IS NOT NULL;

ALTER TABLE documento DROP CONSTRAINT documento_vinculo_ck;
ALTER TABLE documento ADD CONSTRAINT documento_vinculo_ck
    CHECK (num_nonnulls(cliente_id, poliza_id, siniestro_id, agregado_id) >= 1);

ALTER TABLE documento DROP CONSTRAINT documento_tipo_ck;
ALTER TABLE documento ADD CONSTRAINT documento_tipo_ck CHECK (tipo IN
    ('FICHA', 'CONDICIONADO', 'RECIBO', 'PARTE', 'IDENTIFICACION', 'OTRO', 'INFORME'));

ALTER TABLE outbox DROP CONSTRAINT outbox_agregado_ck;
ALTER TABLE outbox ADD CONSTRAINT outbox_agregado_ck
    CHECK (agregado IN ('CLIENTE', 'POLIZA', 'RECIBO', 'SINIESTRO', 'FICHERO'));

COMMIT;
