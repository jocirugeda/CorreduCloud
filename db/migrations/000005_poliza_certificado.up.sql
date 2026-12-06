-- PENDIENTES 2.2 · Pólizas colectivas: los certificados (IdAplicacion) de una
-- misma póliza colectiva comparten número de póliza. El certificado entra en la
-- clave natural; las pólizas individuales lo dejan vacío ('') para que la
-- unicidad funcione sin depender de NULL.
BEGIN;

ALTER TABLE poliza ADD COLUMN certificado VARCHAR(20) NOT NULL DEFAULT '';
ALTER TABLE poliza DROP CONSTRAINT poliza_compania_numero_uk;
ALTER TABLE poliza ADD CONSTRAINT poliza_compania_numero_uk
    UNIQUE (compania_id, numero_poliza, certificado);

COMMIT;
