-- PENDIENTES 2.4 · Ficheros con varios tipos de proceso: se registran como
-- MIXTO y se dividen en un fichero por tipo (eiac.SplitPorTipo), que se
-- registran y procesan por separado.
BEGIN;

ALTER TABLE fichero_eiac DROP CONSTRAINT fichero_eiac_tipo_mensaje_ck;
ALTER TABLE fichero_eiac ADD CONSTRAINT fichero_eiac_tipo_mensaje_ck
    CHECK (tipo_mensaje IN ('POLIZA', 'RECIBO', 'SINIESTRO', 'LIQUIDACION', 'MIXTO'));

COMMIT;
