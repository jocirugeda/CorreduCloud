---
tipo: glosario
---
# Glosario

**Resumen:** significado de los estados, roles, tipos y términos que aparecen
en la wiki de cartera de CorreduCloud.

## Compañías y ramos

- **Compañía**: aseguradora. Se identifica por su **código DGS**, la clave de
  la Dirección General de Seguros y Fondos de Pensiones (DGSFP), p. ej.
  `C0058` o `M0083`.
- **Ramo**: tipo de seguro (autos, hogar, vida…), con el código del estándar
  EIAC. Los ramos **de salud** tratan datos de categoría especial (art. 9
  RGPD): sus fichas no tienen descripción del riesgo ni detalle de siniestros.

## Pólizas

- **Póliza**: contrato con una compañía. La identifican la compañía, el
  número de póliza y, en las colectivas, el **certificado** (cada adherido
  tiene el suyo).
- Estados:
  - **VIGENTE**: en vigor. La «cartera viva» son las pólizas vigentes.
  - **ANULADA**: dada de baja antes de su vencimiento.
  - **SUSPENDIDA**: sin cobertura temporalmente (p. ej. por impago).
  - **VENCIDA**: llegó a su vencimiento y no se renovó.
- **Fecha de efecto**: inicio del periodo en curso. **Efecto inicial**: alta
  de la póliza. **Vencimiento**: fin del periodo en curso (la renovación).
- **Forma de pago**: ANUAL, SEMESTRAL, CUATRIMESTRAL, TRIMESTRAL, BIMESTRAL,
  MENSUAL, UNICA (prima única) o IRREGULAR (recibos fuera de calendario).
- **Prima total**: lo que paga el tomador por el periodo, con impuestos.
  **Prima vigente** de una compañía o ramo: suma de la prima total de sus
  pólizas vigentes.
- **Nueva producción**: póliza dada de alta en la correduría (no traspasada
  de otra).

## Intervinientes (roles)

- **TOMADOR**: contrata la póliza y paga. Es el cliente principal.
- **ASEGURADO**: persona o bien cubierto.
- **CONDUCTOR**: conductor habitual (autos).
- **BENEFICIARIO**: quien cobra la prestación (vida, accidentes).

Una misma persona puede tener varios roles, en una o en varias pólizas. Los
**relacionados** de un cliente son las personas con las que comparte alguna
póliza.

## Recibos

- **Recibo**: cobro de una prima para un periodo.
- Estados: **PENDIENTE** (sin cobrar), **COBRADO**, **DEVUELTO** (el banco lo
  devolvió: gestionar el cobro) y **ANULADO**.
- Tipos: NUEVA_PRODUCCION (primer recibo), CARTERA (renovación),
  PRE_CARTERA (aviso de renovación), SUPLEMENTO (cambio de la póliza),
  MOVIMIENTOS, EXTORNO (devolución de prima al cliente), PAGO_ANTICIPADO,
  PARTICIPACION_BENEFICIOS, APORTACION_EXTRAORDINARIA, APORTACION_PERIODICA y
  TRASPASO (ahorro y previsión).
- Importes: **prima neta** (sin impuestos), **impuestos**, **prima total** y
  **comisión** de la correduría.
- **Liquidado**: la compañía ya ha liquidado el recibo con la correduría.
- El **año** de un recibo es el de su fecha de efecto.

## Siniestros

- **Siniestro**: suceso cubierto que se comunica a la compañía.
- Estados: **ABIERTO**, **EN_TRAMITE**, **CERRADO** y **RECHAZADO** (la
  compañía no lo cubre).
- **Reserva**: lo que la compañía prevé pagar. **Pagado**: lo ya pagado.

## Privacidad

- **Enmascarado**: dato del que solo se muestra una parte, con asteriscos en
  el resto (un DNI con cuatro cifras a la vista, un teléfono con las tres
  últimas, un email con la inicial y el dominio). No es un error: es la
  minimización de datos que exige el RGPD.
- **CLI-…** y **POL-…**: códigos internos de la wiki para clientes y pólizas.
  Son estables entre publicaciones.
