<h1 align="center">S400 scale → openScale</h1>

<p align="center"><b>Get the Bluetooth key and the full weight history of your Xiaomi Body Composition Scale S400 out of the Xiaomi cloud, and move them to openScale so you can use the scale locally.</b><br>
One Windows program: free, no install, no passwords, and your data goes nowhere except Xiaomi.</p>

<p align="center">
  <a href="https://github.com/alialabdev/bascula-s400-openscale/releases/latest"><img alt="Download for Windows" src="https://img.shields.io/badge/Download_for_Windows-ZIP-0f766e?style=for-the-badge&logo=windows&logoColor=white"></a>
</p>
<p align="center">
  <a href="https://github.com/alialabdev/bascula-s400-openscale/releases/latest"><img alt="version" src="https://img.shields.io/github/v/release/alialabdev/bascula-s400-openscale?label=version&color=0f766e"></a>
  <a href="LICENSE"><img alt="license" src="https://img.shields.io/github/license/alialabdev/bascula-s400-openscale?label=license&color=555"></a>
</p>

<p align="center"><a href="#what-it-is-for">What it is for</a> · <a href="#what-it-adds-over-other-tools">What it adds</a> · <a href="#how-to-use-it">How to use it</a> · <a href="#troubleshooting">Troubleshooting</a> · <a href="#security-and-privacy">Privacy</a> · <a href="#credits">Credits</a> · <a href="#for-developers">Developers</a> · <a href="README.md">Español</a></p>

<p align="center"><img src="docs/portada.jpg" alt="Smart scale, the cloud and a phone with a weight chart: the data comes down from the cloud to the phone" width="640"></p>

> **Independent project.** This program is not made, affiliated, sponsored or endorsed by Xiaomi or Yunmai. "Xiaomi", "Xiaomi Home" and "S400" are mentioned only to say which scale and account it works with. It uses the same API as the Xiaomi Home app, which is neither public nor documented: Xiaomi may change it at any time.
>
> The program's messages and instructions are in Spanish for now.

## A person with ideas, and an AI that helps

Behind ALIALAB there is one person with ideas and curiosity, not a team of developers. My technical skills only go so far, and so does my free time. This project exists because I built it with the help of artificial intelligence ([Claude](https://claude.ai), by Anthropic): I bring the idea, the decisions, the testing with a real scale and the care for details; the AI helps me write and review the code. It also builds on other free software projects, listed under [Credits](#credits).

I share it as free software in case it is useful to someone else. If you find a bug or have an idea, please open an issue.

## What it is for

[openScale](https://github.com/oliexdev/openScale) can read the S400 directly over Bluetooth, without the Xiaomi cloud, but it needs the scale's **BLE key** (the key the scale uses to encrypt its data), which only lives in your Xiaomi account. And when you switch to openScale, your history stays behind in Xiaomi.

This program solves both:

1. **Backup.** You sign in by scanning a QR code, and it saves the BLE key and **the full weight history** of every user to your PC, with the raw data (including impedances).
2. **openScale import.** It turns that backup into a CSV file that openScale imports, with body fat, water, muscle, etc. **recomputed with openScale's own formulas**, so your old history and new weigh-ins are consistent. This step makes no network connections.

Until now this took one tool for the key, another with your username and password for the history, and there was no way to bring that history into openScale.

<table>
  <tr>
    <td align="center" width="50%"><img src="docs/capturas/copia.png" alt="Backup: QR sign-in, scale found with its BLE key, history downloaded" width="420"><br><sub>1. Backup</sub></td>
    <td align="center" width="50%"><img src="docs/capturas/openscale.png" alt="openScale conversion: each user's profile data and the generated CSV" width="420"><br><sub>2. Prepare the openScale import</sub></td>
  </tr>
</table>
<p align="center"><sub>Screenshots from a test account with made-up data.</sub></p>

## What it adds over other tools

It builds on two very useful projects (see [Credits](#credits)), each designed for something else. What this program adds:

| | [Xiaomi-cloud-tokens-extractor](https://github.com/PiotrMachowski/Xiaomi-cloud-tokens-extractor) | [SmartScaleConnect](https://github.com/AlexxIT/SmartScaleConnect) | **s400export** |
| --- | --- | --- | --- |
| Designed for | Keys of any Xiaomi device | Syncing scales to Garmin, Home Assistant, etc. | Moving the S400 from Xiaomi to openScale |
| Scale BLE key | Yes | No | Yes |
| Full weight history | No | Yes | Yes, raw data with impedances |
| openScale import | No | No | Yes, with openScale's formulas |
| How you sign in | Username and password, or QR | Username and password in a config file | QR only: the program never sees your password |
| How you use it | Python script or executable, answering console prompts | A YAML config file (or Docker / Home Assistant) | One `.exe`: double-click and scan the QR code |

In short: what used to take two tools, a config file and your password is now a double-click and a QR code. And the openScale step, which did not exist, keeps your history consistent with new weigh-ins because it uses exactly the same calculation (checked bit for bit against openScale's code).

## How to use it

Download `s400export-<version>-windows.zip` from the [latest release](https://github.com/alialabdev/bascula-s400-openscale/releases/latest), right-click → **Extract All…** and open the `s400export` folder (do not run it from inside the zip). If your browser warns that the file is not commonly downloaded, choose **Keep**. `INSTRUCCIONES.txt` inside has every step (in Spanish); here is the summary.

### 1. Backup (BLE key and history)

1. Double-click `s400export.exe`. If Windows shows "Windows protected your PC", click **More info** and **Run anyway** (the program is not signed).
2. A **QR code** opens. Scan it with your **phone camera** (not the Xiaomi Home scanner), check that the page starts with `account.xiaomi.com`, sign in if asked and confirm. Without a phone, open the link shown in the window in your browser.
3. Wait for "Terminado" (done) and press Enter to close the window.

A `s400_YYYY-MM-DD_HHMM` folder is created with `bascula.json` (the **BLE key**: treat it like a password), `historial_completo.json` (every weigh-in exactly as Xiaomi stores it), `historial.csv` (for Excel), `LEEME.txt` (a summary that includes user names and dates: do not share it) and `diagnostico.txt` (a step log with no passwords, keys or personal data, safe to attach to an issue). openScale needs the BLE key to read the S400 over Bluetooth: open `bascula.json` in Notepad, copy the value of `"ble_key"` (without the quotes) and paste it into openScale when it asks for the key while adding the scale.

### 2. Import the history into openScale

1. First do **at least one weigh-in with openScale** and note your profile's birth date, sex and height.
2. **Drag the `s400_YYYY-MM-DD_HHMM` folder and drop it onto `s400export.exe`.** For each user it asks, in Spanish, for the birth date (`AAAA-MM-DD` = YYYY-MM-DD), sex (**M = mujer/female, H = hombre/male**: do not type M for male) and height in cm, exactly as in openScale.
   <sub>Or from PowerShell, in the program's folder: `.\s400export.exe -openscale ".\s400_YYYY-MM-DD_HHMM"` (type `.\s400_` and press Tab to complete the name).</sub>
3. Copy the resulting `openscale_<user>.csv` to your phone (preferably by cable) and in openScale go to **Settings → Data management → Import measurements (CSV)**, then choose your user and the file. Importing again does not create duplicates.
4. Delete the CSV from your phone afterwards: it contains health data.

## Troubleshooting

- **The QR code expired.** It lasts about 5 minutes: run the program again.
- **Xiaomi Home's scanner won't open the QR code.** Use the phone camera or Google Lens.
- **No scale found.** The program checks every Xiaomi server; make sure the scale is in the account you sign in with.
- **Percentages differ from Xiaomi Home.** That is expected: they are recomputed with openScale's formulas, not Xiaomi's. The original Xiaomi values remain in `historial_completo.json` and `historial.csv`.
- **Some columns are missing after import (ECW, ICW, BCM, hydration shift).** openScale creates those types with the first real weigh-in: do one and import again.
- **A weigh-in has only the weight.** It was taken with socks or poor contact, so there is no impedance to compute body composition.
- **Something else fails.** Open an issue with the window text and the content of `diagnostico.txt`. **Never attach `bascula.json` or your history.**

## Security and privacy

Before each release we review the code for security problems and personal data. Here is what you can check yourself in the code:

- **It never sees your password.** Sign-in is confirmed on Xiaomi's own website via a QR code. No tokens are saved: each run asks you to scan the QR code again.
- **Read-only.** It changes nothing in your Xiaomi account or on the scale.
- **Your session only goes to Xiaomi.** The backup talks to Xiaomi's API and sign-in over HTTPS; your session and account cookies are only sent to Xiaomi domains. The openScale conversion connects nowhere. No servers of our own, no analytics, no trackers.
- **Your data stays on your PC**, in the folder it creates. `diagnostico.txt` contains no passwords, keys, identifiers or names, so you can share it if something fails.
- **Built in the open.** The release `.exe` is built by GitHub Actions from this code, and the build is reproducible: build it yourself and the SHA-256 matches.

No review can guarantee there are no bugs. If you find a security problem, please report it privately as explained in [SECURITY.md](SECURITY.md).

## Credits

This program would not exist without these free software projects. Thanks to their authors:

- **[openScale](https://github.com/oliexdev/openScale)** (GPL-3.0): the S400 body composition calculation (`S400BodyComposition`) is translated from its code, and the CSV follows its importer's format. That is why this project is GPL-3.0-or-later.
- **[Xiaomi-cloud-tokens-extractor](https://github.com/PiotrMachowski/Xiaomi-cloud-tokens-extractor)** by Piotr Machowski (MIT): QR sign-in, Xiaomi API signing and encryption, and BLE key retrieval follow its behaviour.
- **[SmartScaleConnect](https://github.com/AlexxIT/SmartScaleConnect)** by Alexey Khit (MIT): the scale history download follows its behaviour.
- **[Go](https://go.dev)** (BSD-3-Clause): the language and standard library it is written with.

Copyright notices and full license texts are in [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md).

**Missing a credit?** This project was built by studying other people's work and I want to acknowledge it properly. If you see something that comes from a project not listed here, or any other problem, please open an issue and I will fix it.

## For developers

| File | Purpose |
| --- | --- |
| `main.go` | Backup flow, options and messages |
| `xiaomi.go`, `crypto.go` | QR sign-in, encrypted Xiaomi API, scales, BLE key and history |
| `export.go` | Backup files (JSON, CSV, LEEME) |
| `openscale.go`, `convert.go` | openScale's calculation translated to Go, and `-openscale` mode |
| `*_test.go`, `pruebas/` | Tests against a simulated Xiaomi cloud, crypto parity and comparison with openScale |
| `docs/DESARROLLO.md` | Technical details, tests and validation (Spanish) |

Standard library only. Build with exactly Go 1.24.7 (`GOTOOLCHAIN` downloads it) to get the same SHA-256 as the release:

```
GOTOOLCHAIN=go1.24.7 GOOS=windows GOARCH=amd64 GOAMD64=v1 CGO_ENABLED=0 go build -trimpath -buildvcs=false -ldflags "-s -w" -o s400export.exe .
go test ./...
```

The openScale calculation was compared bit for bit with its original Kotlin code: 300,520 identical cases. See [docs/DESARROLLO.md](docs/DESARROLLO.md) (Spanish).

## Support the project

The program is free and will stay free. If you find it useful, star the repository or tell other owners of this scale: it helps a lot.

## License and notices

Copyright (C) 2026 ALIALAB.

This program is free software: you can redistribute it and/or modify it under the terms of the [GNU General Public License version 3](LICENSE) or, at your option, any later version (GPL-3.0-or-later). It contains code translated from openScale (GPL-3.0) and behaviour from MIT-licensed projects; see [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md).

**No warranty.** It is distributed in the hope that it will be useful, but WITHOUT ANY WARRANTY; without even the implied warranty of MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE (see the license). Use it at your own risk. Body composition values are estimates and are not suitable for medical diagnosis.

**Trademarks.** Xiaomi, Mi and Xiaomi Home are trademarks of Xiaomi Inc.; Yunmai is a trademark of its owner. This project is independent and not affiliated with, sponsored or endorsed by them.

**Authorship.** Idea, design, testing and direction: ALIALAB. Code written with the help of Claude (Anthropic).
