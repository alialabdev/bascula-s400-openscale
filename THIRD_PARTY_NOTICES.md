# Licencias de terceros y procedencia · Third-party licenses and attribution

**s400export se distribuye bajo la GNU General Public License v3.0 o posterior** ([LICENSE](LICENSE)).
Incluye una traducción a Go del cálculo de composición corporal de openScale (GPL-3.0) y reutiliza
el comportamiento de dos proyectos con licencia MIT, compatible con la GPL.
*s400export is GPL-3.0-or-later. It contains a Go translation of openScale's body composition code
(GPL-3.0) and reuses behaviour from two MIT-licensed projects.*

| Proyecto / Project | Qué se usa / What is used | Dónde / Where | Licencia / License |
| --- | --- | --- | --- |
| [openScale](https://github.com/oliexdev/openScale) 3.1.4 | Cálculo de composición corporal de la S400 (`S400BodyComposition`, `S400HydrationShift`), traducido · S400 body composition, translated | `openscale.go` | GPL-3.0-or-later |
| [openScale](https://github.com/oliexdev/openScale) 3.1.4 | Comportamiento del manejador `MiScaleS400Handler`, del importador CSV (`ImportExportUseCases.importUserFromCsv`) y de `ScaleUser.getAge`; casos de sus pruebas unitarias · Behaviour of its S400 handler, CSV importer and age calculation; cases from its unit tests | `convert.go`, `pruebas/casos_openscale.py` | GPL-3.0-or-later |
| [Xiaomi-cloud-tokens-extractor](https://github.com/PiotrMachowski/Xiaomi-cloud-tokens-extractor), © 2020 Piotr Machowski | Inicio de sesión por QR, firma y cifrado de la API, hogares, dispositivos y BLE key · QR login, API signing/encryption, devices and BLE key | `xiaomi.go`, `crypto.go` | MIT |
| [SmartScaleConnect](https://github.com/AlexxIT/SmartScaleConnect), © 2025 Alexey Khit | Descarga paginada del historial de la báscula · Paginated scale history download | `xiaomi.go` | MIT |
| [Go](https://go.dev) (biblioteca estándar / standard library), © 2009 The Go Authors | Va compilada dentro de `s400export.exe` · Compiled into the executable | `s400export.exe` | BSD-3-Clause |

Xiaomi, Mi y Xiaomi Home son marcas de Xiaomi Inc.; Yunmai es marca de su titular. Este proyecto es
independiente y no está afiliado, patrocinado ni respaldado por Xiaomi ni por Yunmai.
*Xiaomi, Mi and Xiaomi Home are trademarks of Xiaomi Inc. This project is independent and not
affiliated with, sponsored or endorsed by Xiaomi or Yunmai.*

## openScale (https://github.com/oliexdev/openScale), GPL-3.0 o posterior

`openscale.go` traduce `S400BodyComposition` y `S400HydrationShift` del archivo
`android_app/app/src/main/java/com/health/openscale/core/bluetooth/libs/S400BodyComposition.kt`
(openScale 3.1.4, commit 35a67c7eea706d0c0cbd6a48b98f7b352960d0a1). Aviso original:

```
openScale
Copyright (C) 2026 Dany Mestas

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU General Public License as published by
the Free Software Foundation, either version 3 of the License, or
(at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the
GNU General Public License for more details.

You should have received a copy of the GNU General Public License
along with this program.  If not, see <https://www.gnu.org/licenses/>.
```

## Xiaomi-cloud-tokens-extractor (https://github.com/PiotrMachowski/Xiaomi-cloud-tokens-extractor)

```
MIT License

Copyright (c) 2020 Piotr Machowski

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all
copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
SOFTWARE.
```

## SmartScaleConnect (https://github.com/AlexxIT/SmartScaleConnect)

```
MIT License

Copyright (c) 2025 Alexey Khit

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all
copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
SOFTWARE.
```

## Go (https://go.dev), BSD-3-Clause

La biblioteca estándar de Go va compilada dentro de `s400export.exe`.

```
Copyright 2009 The Go Authors.

Redistribution and use in source and binary forms, with or without
modification, are permitted provided that the following conditions are
met:

   * Redistributions of source code must retain the above copyright
notice, this list of conditions and the following disclaimer.
   * Redistributions in binary form must reproduce the above
copyright notice, this list of conditions and the following disclaimer
in the documentation and/or other materials provided with the
distribution.
   * Neither the name of Google LLC nor the names of its
contributors may be used to endorse or promote products derived from
this software without specific prior written permission.

THIS SOFTWARE IS PROVIDED BY THE COPYRIGHT HOLDERS AND CONTRIBUTORS
"AS IS" AND ANY EXPRESS OR IMPLIED WARRANTIES, INCLUDING, BUT NOT
LIMITED TO, THE IMPLIED WARRANTIES OF MERCHANTABILITY AND FITNESS FOR
A PARTICULAR PURPOSE ARE DISCLAIMED. IN NO EVENT SHALL THE COPYRIGHT
OWNER OR CONTRIBUTORS BE LIABLE FOR ANY DIRECT, INDIRECT, INCIDENTAL,
SPECIAL, EXEMPLARY, OR CONSEQUENTIAL DAMAGES (INCLUDING, BUT NOT
LIMITED TO, PROCUREMENT OF SUBSTITUTE GOODS OR SERVICES; LOSS OF USE,
DATA, OR PROFITS; OR BUSINESS INTERRUPTION) HOWEVER CAUSED AND ON ANY
THEORY OF LIABILITY, WHETHER IN CONTRACT, STRICT LIABILITY, OR TORT
(INCLUDING NEGLIGENCE OR OTHERWISE) ARISING IN ANY WAY OUT OF THE USE
OF THIS SOFTWARE, EVEN IF ADVISED OF THE POSSIBILITY OF SUCH DAMAGE.
```
