-- Nota de compañía (desglose de su cartera por ramos): agregado COMPANIA en
-- documento (nota publicada) y en outbox (republicación).
BEGIN;

ALTER TABLE documento DROP CONSTRAINT documento_agregado_ck;
ALTER TABLE documento ADD CONSTRAINT documento_agregado_ck
    CHECK (agregado IN ('CLIENTE', 'POLIZA', 'RECIBO', 'SINIESTRO', 'FICHERO', 'COMPANIA'));

ALTER TABLE outbox DROP CONSTRAINT outbox_agregado_ck;
ALTER TABLE outbox ADD CONSTRAINT outbox_agregado_ck
    CHECK (agregado IN ('CLIENTE', 'POLIZA', 'RECIBO', 'SINIESTRO', 'FICHERO', 'COMPANIA'));

COMMIT;
