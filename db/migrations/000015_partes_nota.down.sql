-- Las notas parciales que ya se hayan escrito quedan en el vault: se retiran
-- a mano (o se regenera el vault desde cero).
BEGIN;

DELETE FROM documento WHERE parte <> '';

DROP INDEX documento_agregado_uk;
CREATE UNIQUE INDEX documento_agregado_uk ON documento (agregado, agregado_id)
    WHERE agregado IS NOT NULL;

ALTER TABLE documento DROP COLUMN parte;

COMMIT;
