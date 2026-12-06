-- CC-12 · Revierte la ampliación de enumerados. Falla si ya hay filas con los
-- valores nuevos: hay que reasignarlas antes de bajar la migración.
BEGIN;

ALTER TABLE poliza DROP CONSTRAINT poliza_forma_pago_ck;
ALTER TABLE poliza ADD CONSTRAINT poliza_forma_pago_ck
    CHECK (forma_pago IN ('ANUAL', 'SEMESTRAL', 'TRIMESTRAL', 'MENSUAL', 'UNICA'));

ALTER TABLE cliente DROP CONSTRAINT cliente_tipo_documento_ck;
ALTER TABLE cliente ADD CONSTRAINT cliente_tipo_documento_ck
    CHECK (tipo_documento IN ('NIF', 'NIE', 'CIF', 'PAS'));

COMMIT;
