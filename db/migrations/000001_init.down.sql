-- CC-05 · Revierte el esquema inicial.
BEGIN;

DROP TABLE IF EXISTS outbox;
DROP TABLE IF EXISTS documento_etiqueta;
DROP TABLE IF EXISTS documento;
DROP TABLE IF EXISTS nota_siniestro;
DROP TABLE IF EXISTS siniestro;
DROP TABLE IF EXISTS recibo;
DROP TABLE IF EXISTS movimiento_poliza;
DROP TABLE IF EXISTS poliza_interviniente;
DROP TABLE IF EXISTS poliza;
DROP TABLE IF EXISTS comunicacion;
DROP TABLE IF EXISTS contacto_cliente;
DROP TABLE IF EXISTS cliente;
DROP TABLE IF EXISTS incidencia_ingesta;
DROP TABLE IF EXISTS fichero_eiac;
DROP TABLE IF EXISTS etiqueta;
DROP TABLE IF EXISTS ramo;
DROP TABLE IF EXISTS compania;

DROP FUNCTION IF EXISTS set_actualizado_en();

COMMIT;
