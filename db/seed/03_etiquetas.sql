-- Semilla de etiquetas base (idempotente).
-- nc_tag_id queda a NULL hasta que `correducloud bootstrap-nextcloud` crea las
-- etiquetas colaborativas en Nextcloud y guarda su identificador.

-- Una etiqueta por compañía y por ramo, derivadas de los catálogos.
INSERT INTO etiqueta (nombre, categoria)
SELECT etiqueta_nc, 'COMPANIA' FROM compania
ON CONFLICT (nombre) DO NOTHING;

INSERT INTO etiqueta (nombre, categoria)
SELECT 'ramo:' || lower(codigo), 'RAMO' FROM ramo
ON CONFLICT (nombre) DO NOTHING;

-- Estados y tipos de documento.
INSERT INTO etiqueta (nombre, categoria) VALUES
    ('estado:vigente',           'ESTADO'),
    ('estado:anulada',           'ESTADO'),
    ('estado:suspendida',        'ESTADO'),
    ('estado:vencida',           'ESTADO'),
    ('estado:pendiente_cobro',   'ESTADO'),
    ('estado:devuelto',          'ESTADO'),
    ('estado:siniestro_abierto', 'ESTADO'),
    ('tipo_doc:ficha',           'TIPO_DOC'),
    ('tipo_doc:condicionado',    'TIPO_DOC'),
    ('tipo_doc:recibo',          'TIPO_DOC'),
    ('tipo_doc:parte',           'TIPO_DOC'),
    ('tipo_doc:identificacion',  'TIPO_DOC'),
    ('tipo_doc:otro',            'TIPO_DOC')
ON CONFLICT (nombre) DO NOTHING;
