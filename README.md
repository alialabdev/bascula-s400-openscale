<h1 align="center">Báscula S400 → openScale</h1>

<p align="center"><b>Saca de la nube de Xiaomi la clave Bluetooth y todo el historial de tu báscula Xiaomi Body Composition Scale S400, y pásalo a openScale para usarla en local.</b><br>
Un solo programa para Windows, gratis, sin instalación, sin contraseñas y sin enviar tus datos a ningún sitio que no sea Xiaomi.</p>

<p align="center">
  <a href="https://github.com/alialabdev/bascula-s400-openscale/releases/latest"><img alt="Descargar para Windows" src="https://img.shields.io/badge/Descargar_para_Windows-ZIP-0f766e?style=for-the-badge&logo=windows&logoColor=white"></a>
</p>
<p align="center">
  <a href="https://github.com/alialabdev/bascula-s400-openscale/releases/latest"><img alt="versión" src="https://img.shields.io/github/v/release/alialabdev/bascula-s400-openscale?label=versi%C3%B3n&color=0f766e"></a>
  <a href="LICENSE"><img alt="licencia" src="https://img.shields.io/github/license/alialabdev/bascula-s400-openscale?label=licencia&color=555"></a>
</p>

<p align="center"><a href="#para-qué-sirve">Para qué sirve</a> · <a href="#qué-aporta-frente-a-otras-herramientas">Qué aporta</a> · <a href="#cómo-usarlo">Cómo usarlo</a> · <a href="#problemas-frecuentes">Problemas frecuentes</a> · <a href="#seguridad-y-privacidad">Privacidad</a> · <a href="#créditos">Créditos</a> · <a href="#para-desarrolladores">Desarrolladores</a> · <a href="README.en.md">English</a></p>

<p align="center"><img src="docs/portada.jpg" alt="Báscula inteligente, la nube y un móvil con la gráfica de peso: los datos bajan de la nube al móvil" width="640"></p>

> **Proyecto independiente.** Este programa no está hecho, afiliado, patrocinado ni respaldado por Xiaomi ni por Yunmai. «Xiaomi», «Xiaomi Home» y «S400» se citan solo para indicar con qué báscula y qué cuenta funciona. Usa la misma API que la app Xiaomi Home, que no es pública ni está documentada: Xiaomi puede cambiarla en cualquier momento.

## Una persona con ideas y una IA que ayuda

Detrás de ALIALAB hay una persona con ideas e inquietudes, no un equipo de programadores. Mis capacidades técnicas llegan hasta donde llegan, y mi tiempo libre también. Este proyecto existe porque lo he desarrollado con la ayuda de la inteligencia artificial ([Claude](https://claude.ai), de Anthropic): yo pongo la idea, las decisiones, las pruebas con la báscula real y el cuidado por los detalles; la IA me ayuda a escribir y revisar el código. Y se apoya en el trabajo de otros proyectos libres, que cito en [Créditos](#créditos).

Lo comparto como software libre por si a alguien más le sirve. Si encuentras un fallo o tienes una idea, abre una *issue*: la leo con gusto.

## Para qué sirve

[openScale](https://github.com/oliexdev/openScale) puede leer la báscula S400 directamente por Bluetooth, sin la nube de Xiaomi, pero para eso necesita su **BLE key** (la clave con la que la báscula cifra sus datos), que solo está en tu cuenta de Xiaomi. Y al pasarte a openScale, tu historial se queda en Xiaomi.

Este programa resuelve las dos cosas:

1. **Copia de seguridad.** Inicias sesión escaneando un QR y descarga en tu PC la BLE key y **todo el historial de pesadas** de todos los usuarios, con los datos en bruto (incluidas las impedancias).
2. **Importación en openScale.** Convierte esa copia en un archivo CSV que openScale importa, con la grasa, el agua, el músculo, etc. **recalculados con las mismas fórmulas que openScale**, para que el historial antiguo y las pesadas nuevas sean coherentes. Este paso no se conecta a internet.

Hasta ahora hacía falta una herramienta para la clave y otra con tu usuario y contraseña para el historial, y no había forma de llevar ese historial a openScale.

<table>
  <tr>
    <td align="center" width="50%"><img src="docs/capturas/copia.png" alt="Copia de seguridad: inicio de sesión por QR, báscula encontrada con su BLE key e historial descargado" width="420"><br><sub>1. Copia de seguridad</sub></td>
    <td align="center" width="50%"><img src="docs/capturas/openscale.png" alt="Conversión a openScale: datos del perfil de cada usuario y CSV generado" width="420"><br><sub>2. Preparar la importación en openScale</sub></td>
  </tr>
</table>
<p align="center"><sub>Capturas con una cuenta de prueba y datos inventados.</sub></p>

## Qué aporta frente a otras herramientas

Se basa en el trabajo de dos proyectos muy útiles (ver [Créditos](#créditos)), cada uno pensado para otra cosa. Lo que añade este programa:

| | [Xiaomi-cloud-tokens-extractor](https://github.com/PiotrMachowski/Xiaomi-cloud-tokens-extractor) | [SmartScaleConnect](https://github.com/AlexxIT/SmartScaleConnect) | **s400export** |
| --- | --- | --- | --- |
| Para qué está pensado | Claves de cualquier dispositivo Xiaomi | Sincronizar básculas con Garmin, Home Assistant, etc. | Pasar la S400 de Xiaomi a openScale |
| BLE key de la báscula | Sí | No | Sí |
| Historial completo de pesadas | No | Sí | Sí, con los datos en bruto e impedancias |
| Importación en openScale | No | No | Sí, con las fórmulas de openScale |
| Cómo inicias sesión | Usuario y contraseña, o QR | Usuario y contraseña en un archivo de configuración | Solo QR: el programa no ve tu contraseña |
| Cómo se usa | Script de Python o ejecutable, con preguntas en la consola | Archivo de configuración YAML (o Docker / Home Assistant) | Un `.exe`: doble clic y escanear el QR |

En resumen: lo que antes eran dos herramientas, un archivo de configuración y tu contraseña, aquí es un doble clic y un QR. Y el paso a openScale, que no existía, deja el historial coherente con las pesadas nuevas porque usa exactamente el mismo cálculo (comprobado bit a bit con el código de openScale).

## Cómo usarlo

Descarga `s400export-<versión>-windows.zip` de la [última versión](https://github.com/alialabdev/bascula-s400-openscale/releases/latest), haz clic derecho → **Extraer todo…** y abre la carpeta `s400export` que aparece (no ejecutes el programa desde dentro del .zip). Si el navegador avisa de que el archivo no se descarga habitualmente, elige **Conservar**. Dentro está `INSTRUCCIONES.txt` con todos los pasos; este es el resumen.

### 1. Copia de seguridad (BLE key e historial)

1. Haz doble clic en `s400export.exe`. Si Windows muestra «Windows protegió su PC», pulsa **Más información** y **Ejecutar de todas formas** (el programa no está firmado).
2. Se abre un **código QR**. Escanéalo con la **cámara del móvil** (no con el escáner de Xiaomi Home), comprueba que la web empieza por `account.xiaomi.com`, inicia sesión si te lo pide y confirma. Sin móvil, abre en el navegador el enlace que aparece en la ventana.
3. Espera a que aparezca «Terminado» y pulsa Enter para cerrar la ventana.

Se crea una carpeta `s400_AAAA-MM-DD_HHMM` con:

| Archivo | Contenido |
| --- | --- |
| `bascula.json` | La **BLE key** de cada báscula. Trátalo como una contraseña. |
| `historial_completo.json` | Todas las pesadas tal como las guarda Xiaomi, sin perder nada. |
| `historial.csv` | Una fila por pesada, para abrir con Excel. |
| `LEEME.txt` | Resumen de la copia. Incluye nombres de usuario y fechas: no lo compartas. |
| `diagnostico.txt` | Registro de pasos, sin contraseñas, claves ni datos personales: es lo que puedes adjuntar si algo falla. |

La BLE key es la que necesita openScale para leer la S400 por Bluetooth: abre `bascula.json` con el Bloc de notas, copia el valor de `"ble_key"` (sin las comillas) y pégalo en openScale cuando, al añadir la báscula, te pida la clave.

### 2. Importar el historial en openScale

1. Haz antes **al menos una pesada con openScale** y anota los datos de tu perfil: fecha de nacimiento, sexo y altura.
2. **Arrastra la carpeta `s400_AAAA-MM-DD_HHMM` y suéltala encima de `s400export.exe`.** Para cada usuario te pide esos tres datos, tal como están en openScale (sexo: **M = mujer, H = hombre**).
   <sub>También desde PowerShell, en la carpeta del programa: `.\s400export.exe -openscale ".\s400_AAAA-MM-DD_HHMM"` (escribe `.\s400_` y pulsa Tab para completar el nombre).</sub>
3. Copia el `openscale_<usuario>.csv` que se crea al móvil (mejor por cable) y en openScale ve a **Ajustes → Gestión de datos → Importar mediciones (CSV)**, elige tu usuario y el archivo. Repetir la importación no duplica nada.
4. Borra el CSV del móvil al terminar: contiene datos de salud.

## Problemas frecuentes

- **El QR ha caducado.** Dura unos 5 minutos: vuelve a ejecutar el programa.
- **El escáner de Xiaomi Home no abre el QR.** Usa la cámara del móvil o Google Lens.
- **No encuentra la báscula.** El programa busca en todos los servidores de Xiaomi; comprueba que la báscula está en la cuenta con la que inicias sesión.
- **Los porcentajes no coinciden con Xiaomi Home.** Es lo esperado: se recalculan con las fórmulas de openScale, que no son las de Xiaomi. Los datos originales de Xiaomi siguen en `historial_completo.json` e `historial.csv`.
- **Faltan columnas al importar (ECW, ICW, BCM, cambio de hidratación).** openScale crea esos tipos con la primera pesada real: haz una y vuelve a importar.
- **Una pesada sale solo con el peso.** Fue con calcetines o con mal contacto y no hay impedancia para calcular la composición.
- **Otra cosa falla.** Abre una *issue* con el texto de la ventana y el contenido de `diagnostico.txt`. **No adjuntes nunca `bascula.json` ni tu historial.**

## Seguridad y privacidad

Antes de publicar cada versión revisamos el código buscando problemas de seguridad y datos personales. Esto es lo que puedes comprobar tú mismo en el código:

- **No ve tu contraseña.** El inicio de sesión se confirma en la propia web de Xiaomi con un QR. El programa no guarda tokens: cada ejecución pide escanear el QR de nuevo.
- **Solo lee.** No cambia nada en tu cuenta de Xiaomi ni en la báscula.
- **Tu sesión solo va a Xiaomi.** La copia de seguridad habla con la API y el inicio de sesión de Xiaomi por HTTPS; la sesión y las cookies de tu cuenta solo se envían a dominios de Xiaomi. La conversión a openScale no se conecta a ningún sitio. No hay servidores propios, analíticas ni rastreadores.
- **Tus datos se quedan en tu PC**, en la carpeta que se crea. `diagnostico.txt` no contiene contraseñas, claves, identificadores ni nombres, para que puedas compartirlo si algo falla.
- **Compilado a la vista.** El `.exe` de Releases se compila en GitHub Actions a partir de este código y la compilación es reproducible: si lo compilas tú, el SHA-256 coincide.

Ninguna revisión garantiza al 100 % que no haya fallos. Si encuentras un problema de seguridad, cuéntanoslo en privado como se explica en [SECURITY.md](SECURITY.md).

## Créditos

Este programa no habría sido posible sin estos proyectos libres. Gracias a sus autores:

- **[openScale](https://github.com/oliexdev/openScale)** (GPL-3.0): el cálculo de composición corporal de la S400 (`S400BodyComposition`) está traducido de su código, y el CSV sigue el formato de su importador. Por eso este proyecto es GPL-3.0-or-later.
- **[Xiaomi-cloud-tokens-extractor](https://github.com/PiotrMachowski/Xiaomi-cloud-tokens-extractor)**, de Piotr Machowski (MIT): el inicio de sesión por QR, la firma y el cifrado de la API de Xiaomi y la obtención de la BLE key siguen su comportamiento.
- **[SmartScaleConnect](https://github.com/AlexxIT/SmartScaleConnect)**, de Alexey Khit (MIT): la descarga del historial de la báscula sigue su comportamiento.
- **[Go](https://go.dev)** (BSD-3-Clause): el lenguaje y la biblioteca estándar con los que está hecho.

Los avisos de copyright y las licencias completas están en [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md).

**¿Falta algún crédito?** Este proyecto se ha hecho mirando el trabajo de otras personas y quiero reconocerlo bien. Si ves algo que viene de un proyecto que no está citado, o cualquier otro problema, abre una *issue* y lo corrijo.

## Para desarrolladores

| Archivo | Para qué |
| --- | --- |
| `main.go` | Flujo de la copia de seguridad, opciones y mensajes |
| `xiaomi.go`, `crypto.go` | Inicio de sesión por QR, API cifrada de Xiaomi, básculas, BLE key e historial |
| `export.go` | Archivos de la copia (JSON, CSV, LEEME) |
| `openscale.go`, `convert.go` | Cálculo de openScale traducido a Go y modo `-openscale` |
| `*_test.go`, `pruebas/` | Pruebas contra una nube de Xiaomi simulada, paridad criptográfica y comparación con openScale |
| `docs/DESARROLLO.md` | Detalles técnicos, pruebas y validación |

Solo usa la biblioteca estándar de Go. Compilar con Go 1.24.7 exacto (lo descarga `GOTOOLCHAIN`), para obtener el mismo SHA-256 que la release:

```
GOTOOLCHAIN=go1.24.7 GOOS=windows GOARCH=amd64 GOAMD64=v1 CGO_ENABLED=0 go build -trimpath -buildvcs=false -ldflags "-s -w" -o s400export.exe .
go test ./...
```

El cálculo de openScale se ha comparado bit a bit con su código original en Kotlin: 300.520 casos idénticos. Ver [docs/DESARROLLO.md](docs/DESARROLLO.md).

## Apoya el proyecto

El programa es gratuito y lo seguirá siendo. Si te resulta útil, deja una estrella en el repositorio o cuéntaselo a otras personas que tengan esta báscula: ayuda mucho.

## Licencia y avisos

Copyright (C) 2026 ALIALAB.

Este programa es software libre: puedes redistribuirlo y modificarlo según la [GNU General Public License versión 3](LICENSE) o, a tu elección, cualquier versión posterior (GPL-3.0-or-later). Incluye código traducido de openScale (GPL-3.0) y comportamiento de proyectos con licencia MIT; los avisos están en [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md).

**Sin garantía.** Se distribuye con la esperanza de que sea útil, pero SIN NINGUNA GARANTÍA, ni siquiera la implícita de COMERCIABILIDAD o IDONEIDAD PARA UN FIN DETERMINADO (consulta la licencia). Úsalo bajo tu responsabilidad. Los valores de composición corporal son estimaciones y no sirven para diagnóstico médico.

**Marcas.** Xiaomi, Mi y Xiaomi Home son marcas de Xiaomi Inc.; Yunmai es marca de su titular. Este proyecto es independiente y no está afiliado, patrocinado ni respaldado por ellos.

**Autoría.** Idea, diseño, pruebas y dirección: ALIALAB. Código escrito con la ayuda de Claude (Anthropic).
