// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 ALIALAB

// s400export: copia de seguridad de la báscula Xiaomi S400 (y otras básculas Xiaomi Home).
//
// Inicia sesión en Xiaomi con un código QR que se escanea con la cámara del móvil,
// obtiene la BLE key de la báscula y descarga todo el historial de pesadas de todos
// los usuarios. Solo lee: no cambia nada en la cuenta ni en la báscula, no guarda
// contraseñas ni tokens y solo envía la sesión a servidores de Xiaomi.
package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"
)

const (
	toolName = "s400export"
	version  = "1.1.1"
)

type Config struct {
	OutBase   string
	Servers   []string
	Transport http.RoundTripper
	Open      func(path string) error
	Out       io.Writer
	Now       func() time.Time
	Tune      func(*Session) // solo para pruebas
}

func main() {
	setupConsole()

	servers := flag.String("servidor", "", "servidores de Xiaomi a revisar, separados por comas (por defecto, todos)")
	outBase := flag.String("salida", "", "carpeta donde crear los resultados (por defecto, la del programa)")
	noPause := flag.Bool("no-pausa", false, "no esperar a que se pulse Enter al terminar")
	osDir := flag.String("openscale", "", "carpeta de una exportación: genera los CSV para importar en openScale (no se conecta a Xiaomi)")
	birth := flag.String("nacimiento", "", "con -openscale y un solo usuario: fecha de nacimiento AAAA-MM-DD")
	sex := flag.String("sexo", "", "con -openscale y un solo usuario: M (mujer) o H (hombre)")
	height := flag.String("altura", "", "con -openscale y un solo usuario: altura en cm")
	flag.Parse()

	stdin := bufio.NewReader(os.Stdin)
	pause := func() {
		if !*noPause {
			fmt.Print("\nPulsa Enter para cerrar...")
			_, _ = stdin.ReadString('\n')
		}
	}

	// Arrastrar una carpeta de copia (o su historial_completo.json) encima del .exe
	// equivale a -openscale <carpeta>.
	if *osDir == "" && flag.NArg() > 0 {
		arg := flag.Arg(0)
		if st, err := os.Stat(arg); err == nil && !st.IsDir() && strings.EqualFold(filepath.Base(arg), "historial_completo.json") {
			arg = filepath.Dir(arg)
		}
		if st, err := os.Stat(arg); flag.NArg() == 1 && err == nil && st.IsDir() {
			*osDir = arg
		} else {
			fmt.Printf("No entiendo: %s\n", strings.Join(flag.Args(), " "))
			fmt.Println("Para preparar la importación en openScale, arrastra la carpeta s400_... encima de s400export.exe.")
			fmt.Println("Si escribes una ruta con espacios, ponla entre comillas.")
			pause()
			os.Exit(2)
		}
	} else if *osDir != "" && flag.NArg() > 0 {
		fmt.Printf("Aviso: se ignora %s (con -openscale solo se usa una carpeta; si la ruta tiene espacios, ponla entre comillas).\n", strings.Join(flag.Args(), " "))
	}

	if *osDir != "" {
		err := runOpenScale(convertConfig{
			Dir: *osDir, Out: os.Stdout, In: stdin, Now: time.Now, Loc: time.Local,
			Birth: *birth, Sex: *sex, Height: *height,
		})
		if err != nil {
			fmt.Printf("\nERROR: %v\n", err)
		}
		pause()
		if err != nil {
			os.Exit(1)
		}
		return
	}

	list := allServers
	if *servers != "" {
		list = nil
		for _, s := range strings.Split(*servers, ",") {
			s = strings.ToLower(strings.TrimSpace(s))
			if !contains(allServers, s) {
				fmt.Printf("Servidor desconocido: %q (válidos: %s)\n", s, strings.Join(allServers, ", "))
				pause()
				os.Exit(2)
			}
			list = append(list, s)
		}
	}

	base := *outBase
	if base == "" {
		base = defaultOutBase()
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	dir, err := run(ctx, Config{
		OutBase: base,
		Servers: list,
		Open:    openFile,
		Out:     os.Stdout,
		Now:     time.Now,
	})
	stop()

	if errors.Is(err, context.Canceled) {
		fmt.Printf("\nCancelado. No se ha cambiado nada en tu cuenta.\n")
		if dir != "" {
			fmt.Printf("Copia incompleta (puede incluir la BLE key) en: %s\n", dir)
		}
	} else if err != nil {
		fmt.Printf("\nERROR: %v\n", err)
		if dir != "" {
			fmt.Printf("Detalles en: %s\n", filepath.Join(dir, "diagnostico.txt"))
		}
	}
	pause()
	if err != nil {
		os.Exit(1)
	}
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

// defaultOutBase devuelve la carpeta del programa. Si el programa se está ejecutando
// desde una carpeta temporal (por ejemplo, abierto directamente dentro del .zip), usa
// Documentos para que los resultados no se pierdan.
func defaultOutBase() string {
	dir := "."
	if exe, err := os.Executable(); err == nil {
		if real, err := filepath.EvalSymlinks(exe); err == nil {
			exe = real
		}
		dir = filepath.Dir(exe)
	}
	tmp := filepath.Clean(os.TempDir())
	if t, err := filepath.EvalSymlinks(tmp); err == nil { // expande nombres cortos 8.3 en Windows
		tmp = t
	}
	tmp = strings.ToLower(strings.TrimRight(tmp, `\/`) + string(os.PathSeparator))
	if abs, err := filepath.Abs(dir); err == nil && strings.HasPrefix(strings.ToLower(abs)+string(os.PathSeparator), tmp) {
		if home, err := os.UserHomeDir(); err == nil {
			docs := filepath.Join(home, "Documents")
			if st, err := os.Stat(docs); err == nil && st.IsDir() {
				return docs
			}
			return home
		}
	}
	return dir
}

func run(ctx context.Context, cfg Config) (dir string, err error) {
	now := cfg.Now
	if now == nil {
		now = time.Now
	}
	out := cfg.Out
	if out == nil {
		out = io.Discard
	}
	p := func(format string, a ...any) { fmt.Fprintf(out, format+"\n", a...) }

	dir, err = newOutDir(cfg.OutBase, now())
	if err != nil {
		return "", fmt.Errorf("no se pudo crear la carpeta de resultados en %s: %w", cfg.OutBase, err)
	}

	log := &Logger{now: now}
	log.Diag("%s %s (%s/%s)", toolName, version, runtime.GOOS, runtime.GOARCH)
	log.Diag("servidores a revisar: %s", strings.Join(cfg.Servers, ", "))
	defer func() {
		if err != nil {
			log.Diag("ERROR: %v", err)
		} else {
			log.Diag("terminado sin errores")
		}
		_ = os.WriteFile(filepath.Join(dir, "diagnostico.txt"), []byte(log.String()), 0o644)
	}()

	s := NewSession(cfg.Transport, log, now)
	if cfg.Tune != nil {
		cfg.Tune(s)
	}

	p("%s %s - copia de seguridad de la báscula Xiaomi", toolName, version)
	p("Copyright (C) 2026 ALIALAB. Software libre GPL-3.0-or-later, SIN NINGUNA GARANTÍA (ver LICENSE).")
	p("Carpeta de resultados: %s", dir)
	if strings.Contains(strings.ToLower(dir), "onedrive") {
		p("AVISO: esta carpeta está dentro de OneDrive y se subirá a la nube (BLE key y datos de")
		p("salud). Si no quieres, mueve s400export a una carpeta fuera de OneDrive, como C:\\s400export.")
	}
	p("")

	// 1. Inicio de sesión con QR ------------------------------------------------
	p("[1/4] Inicio de sesión con código QR")
	qr, err := s.StartQR(ctx)
	if err != nil {
		return dir, err
	}
	qrPath := filepath.Join(dir, "qr_xiaomi.png")
	if err = os.WriteFile(qrPath, qr.PNG, 0o600); err != nil {
		return dir, fmt.Errorf("no se pudo guardar la imagen del QR: %w", err)
	}
	opened := cfg.Open != nil && cfg.Open(qrPath) == nil
	if opened {
		p("  Se ha abierto la imagen del código QR. Si no la ves, ábrela tú:")
	} else {
		p("  Abre esta imagen con el código QR:")
	}
	p("    %s", qrPath)
	p("  Escanéala con la cámara del móvil (o con Google Lens). Se abrirá la web de Xiaomi:")
	p("  comprueba que la dirección empieza por account.xiaomi.com, inicia sesión si te lo")
	p("  pide y confirma el acceso.")
	if qr.LoginURL != "" {
		p("  Sin móvil: abre este enlace en el navegador del PC y haz lo mismo:")
		p("    %s", qr.LoginURL)
	}
	p("  Esperando la confirmación (el código caduca en %d min)...", int(qr.Expires.Round(time.Minute)/time.Minute))
	err = s.WaitQR(ctx, qr)
	_ = os.Remove(qrPath)
	if err != nil {
		return dir, err
	}
	p("  OK: sesión iniciada.")
	p("")

	// 2. Básculas y BLE key -----------------------------------------------------
	p("[2/4] Buscando básculas en tu cuenta...")
	scales, err := s.FindScales(ctx, cfg.Servers)
	if err != nil {
		return dir, err
	}
	if len(scales) == 0 {
		return dir, fmt.Errorf("no se ha encontrado ninguna báscula en tu cuenta de Xiaomi (servidores revisados: %s)",
			strings.Join(cfg.Servers, ", "))
	}
	for _, sc := range scales {
		key := "no disponible"
		if sc.BLEKey != "" {
			key = maskKey(sc.BLEKey)
		}
		p("  OK: \"%s\" (%s), servidor %s, BLE key %s", sc.Name, cleanText(sc.Model), sc.Server, key)
	}
	if err = writeJSON(filepath.Join(dir, "bascula.json"), struct {
		Exported string  `json:"exportado"`
		Tool     string  `json:"herramienta"`
		Warning  string  `json:"aviso"`
		Scales   []Scale `json:"basculas"`
	}{
		Exported: now().Format(time.RFC3339),
		Tool:     toolName + " " + version,
		Warning:  "Contiene la BLE key: trátalo como una contraseña.",
		Scales:   scales,
	}); err != nil {
		return dir, fmt.Errorf("no se pudo guardar bascula.json: %w", err)
	}
	p("")

	// 3. Historial --------------------------------------------------------------
	p("[3/4] Descargando el historial...")
	var refs []scaleRef
	var recs []*Record
	var histErr error
	done := map[string]bool{}
	for _, sc := range scales {
		k := sc.Server + "|" + sc.Model
		if done[k] {
			continue
		}
		done[k] = true
		refs = append(refs, scaleRef{Server: sc.Server, Model: sc.Model, Name: sc.Name})

		raws, herr := s.History(ctx, sc.Server, sc.Model, func(n int) {
			fmt.Fprintf(out, "\r  \"%s\": %d pesadas descargadas", sc.Name, n)
		})
		fmt.Fprintln(out)
		for _, raw := range raws {
			r, perr := parseRecord(sc.Server, raw)
			if perr != nil {
				log.Diag("registro ilegible descartado: %v", perr)
				continue
			}
			recs = append(recs, r)
		}
		if herr != nil {
			histErr = fmt.Errorf("historial de %s: %w", cleanText(sc.Model), herr)
			if errors.Is(herr, context.Canceled) {
				break
			}
		}
	}
	sort.SliceStable(recs, func(i, j int) bool { return recs[i].MS < recs[j].MS })
	sums := summarize(recs)
	if len(recs) == 0 {
		p("  Xiaomi no ha devuelto ninguna pesada.")
	} else {
		p("  OK: %d pesadas", len(recs))
		for _, u := range sums {
			p("     %s", u)
		}
	}
	p("")

	// 4. Archivos ---------------------------------------------------------------
	p("[4/4] Guardando archivos...")
	if err = writeJSON(filepath.Join(dir, "historial_completo.json"), fullHistoryDoc(now(), refs, recs)); err != nil {
		return dir, fmt.Errorf("no se pudo guardar historial_completo.json: %w", err)
	}
	if err = writeCSV(filepath.Join(dir, "historial.csv"), recs); err != nil {
		return dir, fmt.Errorf("no se pudo guardar historial.csv: %w", err)
	}
	if err = writeReadme(filepath.Join(dir, "LEEME.txt"), now(), scales, recs, sums, histErr != nil); err != nil {
		return dir, fmt.Errorf("no se pudo guardar LEEME.txt: %w", err)
	}
	log.Diag("archivos guardados: %d pesadas, %d usuarios", len(recs), len(sums))
	p("  OK: bascula.json, historial_completo.json, historial.csv, LEEME.txt")
	p("")

	if histErr != nil {
		return dir, fmt.Errorf("%w (se han guardado las %d pesadas descargadas hasta ese momento)", histErr, len(recs))
	}
	p("Terminado. Los archivos están en:")
	p("  %s", dir)
	p("")
	p("Siguientes pasos:")
	p("  - La BLE key está en bascula.json (campo \"ble_key\"): es la que pide openScale para")
	p("    leer la báscula por Bluetooth.")
	p("  - Para pasar el historial a openScale, haz antes una pesada con openScale y luego")
	p("    arrastra la carpeta %s encima de s400export.exe.", filepath.Base(dir))
	return dir, nil
}
