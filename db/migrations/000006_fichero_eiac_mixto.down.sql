BEGIN;

UPDATE fichero_eiac SET tipo_mensaje = NULL WHERE tipo_mensaje = 'MIXTO';
ALTER TABLE fichero_eiac DROP CONSTRAINT fichero_eiac_tipo_mensaje_ck;
ALTER TABLE fichero_eiac ADD CONSTRAINT fichero_eiac_tipo_mensaje_ck
    CHECK (tipo_mensaje IN ('POLIZA', 'RECIBO', 'SINIESTRO', 'LIQUIDACION'));

COMMIT;
