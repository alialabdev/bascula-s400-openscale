# Seguridad · Security

## Cómo avisar de un problema

Si encuentras un problema de seguridad, **no abras una *issue* pública**. Usa el botón **Report a vulnerability** de la pestaña **Security** de este repositorio: el aviso llega en privado. Cuenta qué has visto y cómo reproducirlo. Intentaremos responder en unos días y publicar una versión corregida lo antes posible.

**No incluyas nunca** tu BLE key, tu `bascula.json`, tu historial ni capturas con tus datos en un aviso o una *issue*. Si hace falta información para un fallo, basta con `diagnostico.txt`, que no contiene contraseñas, claves ni datos personales.

## How to report a problem

If you find a security problem, **please do not open a public issue**. Use the **Report a vulnerability** button in this repository's **Security** tab, which sends the report privately. Describe what you found and how to reproduce it. We will try to reply within a few days and publish a fixed version as soon as possible.

**Never include** your BLE key, your `bascula.json`, your weight history or screenshots with your data in a report or issue. For bug reports, `diagnostico.txt` is enough: it contains no passwords, keys or personal data.

## Qué se revisa antes de cada versión · What is reviewed before each release

- Todo va por HTTPS y solo en el modo de copia de seguridad; el modo `-openscale` no usa la red. La API y la confirmación del QR solo se aceptan de dominios de Xiaomi (`xiaomi.com`, `mi.com` y subdominios), y las redirecciones de la API también; la imagen del QR y el inicio de sesión siguen las direcciones HTTPS que entrega Xiaomi, y las cookies de la cuenta solo se envían a los dominios que las crearon. · Everything uses HTTPS and only in backup mode; `-openscale` makes no network connections. The API and the QR confirmation are only accepted from Xiaomi domains (API redirects too); the QR image and sign-in follow the HTTPS addresses Xiaomi returns, and account cookies are only sent to the domains that set them.
- No maneja ni guarda contraseñas: el inicio de sesión se confirma en la web de Xiaomi con un QR. Los tokens de sesión solo viven en memoria y no se escriben en ningún archivo ni en la consola. · It never handles or stores passwords; session tokens live only in memory and are never written to disk or the console.
- Solo lee: no cambia nada en la cuenta de Xiaomi ni en la báscula. · Read-only: it changes nothing in the Xiaomi account or on the scale.
- `diagnostico.txt` no contiene tokens, claves, identificadores ni nombres (las pruebas automáticas comprueban que no salen los tokens, la key, el identificador de la cuenta ni los nombres de usuario de prueba). · `diagnostico.txt` contains no tokens, keys, identifiers or names (the automated tests check that tokens, the key, the account ID and the test user names do not appear).
- El `.exe` de Releases se compila en GitHub Actions a partir de este código, con las acciones fijadas por hash, y la compilación es reproducible: puedes compilarlo tú y comparar el SHA-256. · The release `.exe` is built by GitHub Actions from this code (actions pinned by hash) and the build is reproducible: build it yourself and compare the SHA-256.
- El repositorio no contiene datos personales, claves ni contraseñas: las pruebas usan una nube de Xiaomi simulada con datos inventados. · The repository contains no personal data, keys or passwords: tests use a simulated Xiaomi cloud with made-up data.

## Versiones con soporte · Supported versions

Solo la última versión publicada en Releases. · Only the latest version published in Releases.
