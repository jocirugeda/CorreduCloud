-- Semilla de etiquetas base (idempotente).
-- nc_tag_id queda a NULL hasta que `correducloud bootstrap-nextcloud` crea las
-- etiquetas colaborativas en Nextcloud y guarda su identificador.

-- Etiquetas de compañía y de ramo, tomadas de los catálogos (varios ramos pueden
-- compartir etiqueta: ramo:auto, ramo:salud, ramo:multirriesgo).
INSERT INTO etiqueta (nombre, categoria)
SELECT etiqueta_nc, 'COMPANIA' FROM compania
ON CONFLICT (nombre) DO NOTHING;

INSERT INTO etiqueta (nombre, categoria)
SELECT DISTINCT etiqueta_nc, 'RAMO' FROM ramo
ON CONFLICT (nombre) DO NOTHING;

-- Etiquetas de ramo huérfanas (p. ej. las antiguas ramo:<código>) que
-- aún no se han creado en Nextcloud; las que ya existen allí se conservan.
DELETE FROM etiqueta e
 WHERE e.categoria = 'RAMO'
   AND e.nc_tag_id IS NULL
   AND NOT EXISTS (SELECT 1 FROM ramo r WHERE r.etiqueta_nc = e.nombre);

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
