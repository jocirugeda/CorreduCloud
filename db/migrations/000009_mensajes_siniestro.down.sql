BEGIN;

DROP INDEX documento_nota_siniestro_idx;
ALTER TABLE documento
    DROP COLUMN clase_eiac,
    DROP COLUMN descripcion,
    DROP COLUMN nota_siniestro_id;

ALTER TABLE nota_siniestro
    DROP CONSTRAINT nota_siniestro_mensaje_uk,
    DROP COLUMN origen_fichero_id,
    DROP COLUMN titulo_entidad,
    DROP COLUMN titulo,
    DROP COLUMN ambito,
    DROP COLUMN sistema,
    DROP COLUMN id_mensaje;

UPDATE fichero_eiac SET tipo_mensaje = NULL WHERE tipo_mensaje = 'MENSAJE';
ALTER TABLE fichero_eiac DROP CONSTRAINT fichero_eiac_tipo_mensaje_ck;
ALTER TABLE fichero_eiac ADD CONSTRAINT fichero_eiac_tipo_mensaje_ck
    CHECK (tipo_mensaje IN ('POLIZA', 'RECIBO', 'SINIESTRO', 'LIQUIDACION', 'MIXTO'));

COMMIT;
