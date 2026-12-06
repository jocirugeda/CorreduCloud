-- Falla si hay certificados de una misma colectiva: habría que fusionarlos antes.
BEGIN;

ALTER TABLE poliza DROP CONSTRAINT poliza_compania_numero_uk;
ALTER TABLE poliza ADD CONSTRAINT poliza_compania_numero_uk UNIQUE (compania_id, numero_poliza);
ALTER TABLE poliza DROP COLUMN certificado;

COMMIT;
