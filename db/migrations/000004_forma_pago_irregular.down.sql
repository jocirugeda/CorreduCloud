BEGIN;

UPDATE poliza SET forma_pago = NULL WHERE forma_pago = 'IRREGULAR';
ALTER TABLE poliza DROP CONSTRAINT poliza_forma_pago_ck;
ALTER TABLE poliza ADD CONSTRAINT poliza_forma_pago_ck CHECK (forma_pago IN
    ('ANUAL', 'SEMESTRAL', 'CUATRIMESTRAL', 'TRIMESTRAL', 'BIMESTRAL', 'MENSUAL', 'UNICA'));

COMMIT;
