-- Semilla de ramos (idempotente).
-- codigo: clave de ramo de los ficheros EIAC V06 (tipo claves_ramo del XSD), que es
-- lo que el lector emite en RamoDGS. nombre: denominación del ramo según
-- xsd/catalogo_ramos_dgs_eiac.json (Anexo de la Ley 20/2015, LOSSEAR).
--
-- El catálogo numera los ramos 1-19 (No Vida) y V1-V7 (Vida). Las claves del XSD
-- se forman como <grupo><nº de ramo><modalidad>, con grupo 1 = Vida y 2 = No Vida;
-- p. ej. 2101 = No Vida, ramo 10, modalidad 1 (correspondencia confirmada).
--
-- etiqueta: etiqueta de Obsidian (anidada, sin espacios). Los ramos principales de
-- las agrupaciones comerciales del catálogo llevan la de su agrupación
-- (10 → ramo/auto, 02 → ramo/salud); el 08 es el principal de HOGAR,
-- COMERCIO_PYME y COMUNIDADES, que no se distinguen por el código de ramo, y lleva
-- ramo/multirriesgo. El resto lleva la denominación del ramo (ramo/vida,
-- ramo/decesos...).
--
-- datos_salud = true marca los ramos con datos de categoría especial (RGPD art. 9):
-- accidentes, enfermedad y vida.
INSERT INTO ramo (codigo, nombre, datos_salud, etiqueta) VALUES
    ('111',  'Vida',                                                                true,  'ramo/vida'                                                              ), -- DGS V1
    ('121',  'Nupcialidad y natalidad',                                             true,  'ramo/nupcialidad_y_natalidad'                                           ), -- DGS V2
    ('211',  'Accidentes',                                                          true,  'ramo/accidentes'                                                        ), -- DGS 1
    ('221',  'Enfermedad',                                                          true,  'ramo/salud'                                                             ), -- DGS 2
    ('231',  'Vehículos terrestres',                                                false, 'ramo/vehiculos_terrestres'                                              ), -- DGS 3
    ('241',  'Vehículos ferroviarios',                                              false, 'ramo/vehiculos_ferroviarios'                                            ), -- DGS 4
    ('251',  'Vehículos aéreos',                                                    false, 'ramo/vehiculos_aereos'                                                  ), -- DGS 5
    ('261',  'Vehículos marítimos, lacustres y fluviales',                          false, 'ramo/vehiculos_maritimos_lacustres_y_fluviales'                         ), -- DGS 6
    ('271',  'Mercancías transportadas',                                            false, 'ramo/mercancias_transportadas'                                          ), -- DGS 7
    ('272',  'Mercancías transportadas (modalidad 2)',                              false, 'ramo/mercancias_transportadas'                                          ), -- DGS 7
    ('273',  'Mercancías transportadas (modalidad 3)',                              false, 'ramo/mercancias_transportadas'                                          ), -- DGS 7
    ('281',  'Incendio y elementos naturales',                                      false, 'ramo/multirriesgo'                                                      ), -- DGS 8
    ('282',  'Incendio y elementos naturales (modalidad 2)',                        false, 'ramo/multirriesgo'                                                      ), -- DGS 8
    ('291',  'Otros daños a los bienes',                                            false, 'ramo/otros_danos_a_los_bienes'                                          ), -- DGS 9
    ('2101', 'Responsabilidad civil en vehículos terrestres automóviles',           false, 'ramo/auto'                                                              ), -- DGS 10
    ('2111', 'Responsabilidad civil en vehículos aéreos',                           false, 'ramo/responsabilidad_civil_en_vehiculos_aereos'                         ), -- DGS 11
    ('2121', 'Responsabilidad civil en vehículos marítimos, lacustres y fluviales', false, 'ramo/responsabilidad_civil_en_vehiculos_maritimos_lacustres_y_fluviales'), -- DGS 12
    ('2131', 'Responsabilidad civil en general',                                    false, 'ramo/responsabilidad_civil_en_general'                                  ), -- DGS 13
    ('2141', 'Crédito',                                                             false, 'ramo/credito'                                                           ), -- DGS 14
    ('2151', 'Caución',                                                             false, 'ramo/caucion'                                                           ), -- DGS 15
    ('2161', 'Pérdidas pecuniarias diversas',                                       false, 'ramo/perdidas_pecuniarias_diversas'                                     ), -- DGS 16
    ('2171', 'Defensa jurídica',                                                    false, 'ramo/defensa_juridica'                                                  ), -- DGS 17
    ('2181', 'Asistencia',                                                          false, 'ramo/asistencia'                                                        ), -- DGS 18
    ('2191', 'Decesos',                                                             false, 'ramo/decesos'                                                           )  -- DGS 19
ON CONFLICT (codigo) DO UPDATE
    SET nombre      = EXCLUDED.nombre,
        datos_salud = EXCLUDED.datos_salud,
        etiqueta    = EXCLUDED.etiqueta;

-- Limpieza de los códigos provisionales de versiones anteriores de esta semilla
-- (AUTOS, HOGAR...), salvo que alguna póliza ya los use.
DELETE FROM ramo r
 WHERE r.codigo IN ('AUTOS', 'HOGAR', 'COMUN', 'COMER', 'PYME', 'RC',
                    'VIDA', 'SALUD', 'ACCID', 'DECES', 'TRANS', 'OTROS')
   AND NOT EXISTS (SELECT 1 FROM poliza p WHERE p.ramo_id = r.id);
