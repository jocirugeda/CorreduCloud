-- Las notas de Compañías/ que ya se hayan escrito quedan en el vault: se
-- retiran a mano.
BEGIN;

DELETE FROM documento WHERE agregado = 'COMPANIA';
DELETE FROM outbox WHERE agregado = 'COMPANIA';

ALTER TABLE documento DROP CONSTRAINT documento_agregado_ck;
ALTER TABLE documento ADD CONSTRAINT documento_agregado_ck
    CHECK (agregado IN ('CLIENTE', 'POLIZA', 'RECIBO', 'SINIESTRO', 'FICHERO'));

ALTER TABLE outbox DROP CONSTRAINT outbox_agregado_ck;
ALTER TABLE outbox ADD CONSTRAINT outbox_agregado_ck
    CHECK (agregado IN ('CLIENTE', 'POLIZA', 'RECIBO', 'SINIESTRO', 'FICHERO'));

COMMIT;
