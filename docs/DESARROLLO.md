# s400export — notas de desarrollo

Versión **1.1.1** (2026-12-01). Exportación validada con una cuenta real en la 1.0.0;
conversión a openScale verificada contra el código original de openScale.

Herramientas para la báscula Xiaomi Body Composition Scale S400 (MJTZC01YM,
`yunmai.scales.ms104`). Un único ejecutable de Windows, sin instalación, escrito en Go
usando solo la librería estándar. Licencia **GPL-3.0 o posterior** (ver `THIRD_PARTY_NOTICES.md`).

1. **Exportación** (modo normal): copia de seguridad desde la nube de Xiaomi de la BLE key
   y del historial completo de todos los usuarios.
2. **Conversión a openScale** (`-openscale <carpeta>`): convierte una exportación ya hecha
   en archivos CSV que openScale importa, con la composición corporal calculada exactamente
   como la calcula openScale en una pesada en directo. No se conecta a ningún sitio.

## 1. Exportación

| Paso | Qué hace | Copiado del comportamiento de |
|---|---|---|
| 1. Inicio de sesión | Código QR que se escanea con la cámara del móvil, o enlace equivalente abierto en el navegador (`/longPolling/loginUrl`, espera, `serviceToken`). El programa no maneja contraseñas, captchas ni 2FA | Xiaomi-cloud-tokens-extractor |
| 2. Básculas | Hogares propios y compartidos, dispositivos y `blt_get_beaconkey` en todos los servidores (`cn, de, us, ru, tw, sg, in, i2`) | Xiaomi-cloud-tokens-extractor |
| 3. Historial | `/eco/common/scale/getUserDataByPage` (o `/eco/scale/getData` en `cn`), paginado, todos los usuarios | SmartScaleConnect |
| 4. Archivos | Carpeta nueva `s400_AAAA-MM-DD_HHMM` con `bascula.json`, `historial_completo.json`, `historial.csv`, `LEEME.txt`, `diagnostico.txt` | propio |

Solo lee: no modifica nada en la cuenta ni en la báscula, no guarda contraseñas ni
tokens (cada ejecución pide escanear el QR) y la sesión solo se envía a dominios de Xiaomi.

Diferencias con los proyectos originales:

- **Datos en bruto completos.** SmartScaleConnect descarta campos al convertir a CSV
  (entre ellos las impedancias `bodyRes` y `bodyRes2`). Aquí se guarda cada registro
  tal cual en `historial_completo.json` (el texto JSON de `data` se convierte a objeto
  sin cambiar nada) y el CSV incluye las impedancias.
- **Paginación más robusta.** Se detiene con una página vacía, sin registros nuevos o
  sin avance en el tiempo, y elimina duplicados exactos entre páginas.
- **Modo alternativo.** Si la primera página del historial falla con los parámetros
  en el cuerpo (como SmartScaleConnect), se reintenta con los parámetros en la URL
  (como token_extractor).
- **Fallos parciales.** Si el historial falla a mitad, se guardan las pesadas ya
  descargadas y `LEEME.txt` lo indica.
- **Diagnóstico sin datos sensibles.** `diagnostico.txt` registra pasos, códigos HTTP y
  recuentos; nunca tokens, claves, identificadores ni nombres.

## 2. Conversión a openScale

```
s400export.exe -openscale <carpeta s400_AAAA-MM-DD_HHMM>
```

Por cada usuario de Xiaomi pide la fecha de nacimiento, el sexo y la altura **tal como
están en su perfil de openScale** (con un solo usuario se pueden pasar con `-nacimiento`,
`-sexo` y `-altura`). Escribe en la misma carpeta `openscale_<usuario>.csv` y
`openscale_LEEME.txt`; no modifica los archivos de la exportación.

Cómo replica una pesada en directo de openScale 3.1.4 (`MiScaleS400Handler`):

- Peso e impedancias en décimas, convertidos a Float como `raw / 10f`.
  `bodyRes` (≈ 500 Ω) es la banda de 50 kHz → `IMPEDANCE_LOW`; `bodyRes2` (≈ 460 Ω)
  la de 250 kHz → `IMPEDANCE`. Sin banda alta se usa la baja para ambas, como el original.
- Edad en años cumplidos en la fecha de cada pesada (`ScaleUser.getAge`).
- Cálculo `S400BodyComposition.compute` con los ajustes predeterminados: fórmula ósea
  `MI_LEGACY` (regresión por impedancia) y metabolismo basal `CUNNINGHAM_1991`.
- Columnas guardadas igual que el manejador: `BODY_FAT`, `WATER`, `MUSCLE`, `BONE`, `LBM`,
  `VISCERAL_FAT`, `BMR`, `PROTEIN`, `ECW`, `ICW`, `BCM` y `HYDRATION_SHIFT` (respecto a la
  pesada anterior del mismo usuario), más `COMMENT` para identificar lo importado.
- Formato del importador (`ImportExportUseCases.importUserFromCsv`): coma, punto decimal,
  `DATE` en ISO `yyyy-MM-dd`, `TIME` en `HH:mm:ss` local, sin BOM, pulso entero.

Diferencias inevitables: las pesadas sin impedancia se importan solo con peso y pulso (en
directo openScale no las guardaría) y la primera pesada importada no tiene cambio de
hidratación. Los tipos `ECW`, `ICW`, `BCM` y `HYDRATION_SHIFT` los crea openScale con la
primera pesada real: hay que importar después de ella o esas columnas se omiten.

## Archivos

| Archivo | Contenido |
|---|---|
| `main.go` | Flujo de la exportación, opciones y mensajes de consola |
| `xiaomi.go` | Inicio de sesión QR, API cifrada, básculas, BLE key e historial |
| `crypto.go` | Nonce, firma y cifrado RC4 de la API de Xiaomi |
| `export.go` | Conversión de registros, CSV para Excel, JSON y LEEME |
| `openscale.go` | Traducción del cálculo de composición de openScale (GPL-3.0) |
| `convert.go` | Modo `-openscale`: CSV de importación por usuario |
| `console_*.go` | Consola UTF-8 y apertura de la imagen del QR según el sistema |
| `*_test.go` | Pruebas (ver abajo) |
| `pruebas/parity.py` | Vectores de cifrado con el código original de token_extractor |
| `pruebas/casos_openscale.py`, `pruebas/OpenScaleHarness.kt` | Comparación con el código original de openScale |
| `LICENSE`, `THIRD_PARTY_NOTICES.md` | GPL-3.0 y avisos de openScale, token_extractor y SmartScaleConnect |

## Compilar

Compila con Go 1.22 o posterior, pero para obtener el mismo SHA-256 que la release hay que
usar Go 1.24.7 exacto: `go.mod` solo fija el mínimo, por eso se pone `GOTOOLCHAIN=go1.24.7`. Compilar para amd64 con el nivel por defecto (sin
`GOAMD64=v3`), para que no se fusionen operaciones en coma flotante.

```
GOTOOLCHAIN=go1.24.7 GOOS=windows GOARCH=amd64 GOAMD64=v1 CGO_ENABLED=0 go build -trimpath -buildvcs=false -ldflags "-s -w" -o s400export.exe .
```

Opciones: `-servidor de`, `-salida <carpeta>`, `-no-pausa`, `-openscale <carpeta>`,
`-nacimiento AAAA-MM-DD`, `-sexo M|H`, `-altura <cm>`.

## Pruebas

```
go test ./...
```

- **Exportación de extremo a extremo** contra un Xiaomi simulado que verifica la firma y
  el cifrado de cada petición: QR que tarda, servidor que rechaza la sesión, paginación con
  solapes, 3 usuarios, pesadas sin impedancia, registros de tipo 3, modo alternativo, fallo
  a mitad de descarga, cuenta sin báscula y ausencia de secretos en consola y diagnóstico.
- **Conversión a openScale** sobre esa exportación: archivos por usuario, columnas,
  fechas en hora local, asignación de bandas, edad, composición, cambio de hidratación,
  y validación de cada fila con las reglas del importador de openScale.
- **Paridad criptográfica** con token_extractor (Python 3 y `pycryptodome`):

  ```
  python3 -I pruebas/parity.py <ruta>/token_extractor.py vectores.json
  PARITY_VECTORS=vectores.json go test -run Parity .
  ```

- **Comparación con openScale** (Java 17+ y el compilador de Kotlin): compila el
  `S400BodyComposition.kt` original sin modificar (sha256 `8c6cf75e…607c81`) y compara
  bit a bit los 25 valores de cada caso.

  ```
  python3 -I pruebas/casos_openscale.py <dir>
  cp <openScale>/android_app/app/src/main/java/com/health/openscale/core/bluetooth/libs/S400BodyComposition.kt <dir>/
  kotlinc <dir>/S400BodyComposition.kt pruebas/OpenScaleHarness.kt -include-runtime -d <dir>/harness.jar
  java -cp <dir>/harness.jar OpenScaleHarnessKt <dir>/inputs.csv <dir>/expected.csv <dir>/hydration.csv <dir>/hydration_expected.csv
  OPENSCALE_DIFF_DIR=<dir> go test -run Differential .
  ```

  Resultado del 07/11/2026 (Kotlin 2.2.21, Java 21): **300.520 casos idénticos bit a bit**
  (fiables, aproximados, no fiables y fuera de rango; bandas invertidas; límites exactos)
  y 50.000 casos de cambio de hidratación idénticos.

## Validación con una cuenta real

Exportación, versión 1.0.0, cuenta europea (servidor `de`), una báscula y un usuario:

| Comprobación | Resultado |
|---|---|
| Inicio de sesión por QR (escaneado con la cámara del móvil) | OK |
| BLE key de `bascula.json` igual a la de token_extractor | OK |
| Historial completo desde el día de la compra, sin pesadas sin asignar | OK |
| Hora de las pesadas igual a la de la app | OK |
| Impedancias en el CSV | OK (`impedancia_1` ≈ 500, `impedancia_2` ≈ 460) |

Observaciones: la consulta usa los parámetros en el cuerpo (no hizo falta el modo
alternativo); las páginas no se solapan; los registros reales son de tipo 2
(`fromSource` 2, sin campo `reportFrom`). Sin probar todavía: varios usuarios en la
misma báscula y servidores distintos de `de`.

## Historial de versiones

- **1.1.1** (2026-12-01): primera versión pública, tras una auditoría de seguridad.
  Los errores de red ya no muestran la URL completa (podía llevar `ssecurity` o el ticket
  de inicio de sesión a la consola y a `diagnostico.txt`); todo va por HTTPS y la API, la
  confirmación del QR y las redirecciones de la API solo se aceptan de dominios de Xiaomi; `historial.csv` neutraliza textos que Excel tomaría como
  fórmulas; se quitan caracteres de control y de dirección de texto de lo que llega del
  servidor; los mensajes de error del servidor se recortan; en las redirecciones del inicio de
  sesión no se envía la dirección anterior (`Referer`); dos usuarios cuyo nombre da el
  mismo archivo ya no se pisan; compilación reproducible con Go 1.24.7 exacto.
  Usabilidad: arrastrar la carpeta de la copia encima del .exe prepara la importación en
  openScale (equivale a `-openscale`), y al terminar se indican los siguientes pasos.
- **1.1.0** (2026-11-07): modo `-openscale` para importar el historial en openScale con
  la composición calculada como openScale. Licencia GPL-3.0 o posterior.
- **1.0.1** (2026-11-07): instrucción de escaneo con la cámara del móvil (el escáner de
  Xiaomi Home no sirve para este QR) y enlace equivalente al QR para abrirlo en el
  navegador del PC. El núcleo no cambia.
- **1.0.0** (2026-11-07): primera versión, validada con una cuenta real.
