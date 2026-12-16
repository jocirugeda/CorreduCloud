-- Mensajes de siniestro de EIAC V07.1 (objeto <Mensaje>, proceso 601) y sus
-- adjuntos (PENDIENTES 1.11).
--
-- * Cada mensaje es una nota de tramitación del siniestro (nota_siniestro),
--   identificada por IdMensaje: reingerirlo no la duplica.
-- * Cada adjunto recibido se copia al vault y se registra como documento del
--   siniestro, vinculado a la nota del mensaje que lo trae.
-- * Los ficheros de mensajes se registran con tipo_mensaje = 'MENSAJE'.
BEGIN;

ALTER TABLE fichero_eiac DROP CONSTRAINT fichero_eiac_tipo_mensaje_ck;
ALTER TABLE fichero_eiac ADD CONSTRAINT fichero_eiac_tipo_mensaje_ck
    CHECK (tipo_mensaje IN ('POLIZA', 'RECIBO', 'SINIESTRO', 'LIQUIDACION', 'MENSAJE', 'MIXTO'));

ALTER TABLE nota_siniestro
    ADD COLUMN id_mensaje        VARCHAR(40),
    ADD COLUMN sistema           BOOLEAN,
    ADD COLUMN ambito            VARCHAR(2),
    ADD COLUMN titulo            VARCHAR(5),
    ADD COLUMN titulo_entidad    TEXT,
    ADD COLUMN origen_fichero_id UUID REFERENCES fichero_eiac (id) ON DELETE SET NULL,
    ADD CONSTRAINT nota_siniestro_mensaje_uk UNIQUE (siniestro_id, id_mensaje);

ALTER TABLE documento
    ADD COLUMN nota_siniestro_id BIGINT REFERENCES nota_siniestro (id) ON DELETE RESTRICT,
    ADD COLUMN descripcion       TEXT,
    ADD COLUMN clase_eiac        VARCHAR(10);

CREATE INDEX documento_nota_siniestro_idx ON documento (nota_siniestro_id)
    WHERE nota_siniestro_id IS NOT NULL;

COMMIT;
