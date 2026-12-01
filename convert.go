// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 ALIALAB

package main

// Modo -openscale: convierte una exportación ya hecha (historial_completo.json) en
// archivos CSV que la función "Importar mediciones (CSV)" de openScale acepta.
// No se conecta a ningún sitio. La composición corporal se calcula con las mismas
// fórmulas, los mismos ajustes y los mismos redondeos que openScale aplica a una
// pesada en directo (ver openscale.go):
//   - fórmula ósea: regresión basada en impedancia (MI_LEGACY, la predeterminada)
//   - metabolismo basal: Cunningham 1991 (la predeterminada)

import (
	"bufio"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

type convertConfig struct {
	Dir    string
	Out    io.Writer
	In     *bufio.Reader
	Now    func() time.Time
	Loc    *time.Location
	Birth  string // -nacimiento (solo si hay un usuario)
	Sex    string // -sexo
	Height string // -altura
}

type osProfile struct {
	Birth   time.Time
	SexMale bool
	Height  float32
}

// Columnas del CSV de importación: nombres exactos que openScale deriva de cada tipo.
var osColumns = []string{
	"DATE", "TIME", "WEIGHT", "HEART_RATE", "IMPEDANCE", "IMPEDANCE_LOW",
	"BODY_FAT", "WATER", "MUSCLE", "BONE", "LBM", "VISCERAL_FAT", "BMR", "PROTEIN",
	"ECW", "ICW", "BCM", "HYDRATION_SHIFT", "COMMENT",
}

func osComment() string { return "Importado de Xiaomi (" + toolName + " " + version + ")" }

func num(v any) (float64, bool) {
	switch x := v.(type) {
	case json.Number:
		f, err := x.Float64()
		return f, err == nil
	case float64:
		return x, true
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(x), 64)
		return f, err == nil && !math.IsNaN(f) && !math.IsInf(f, 0)
	}
	return 0, false
}

// tenths reproduce la lectura de la báscula: valor en décimas convertido a Float (raw / 10f).
func tenths(v any) opt32 {
	f, ok := num(v)
	if !ok || f <= 0 || f >= 100000 || math.IsNaN(f) || math.IsInf(f, 0) {
		return none
	}
	raw := math.Round(f * 10)
	if raw <= 0 {
		return none
	}
	return some(float32(raw) / float32(10))
}

func f32s(o opt32) string {
	if !o.OK {
		return ""
	}
	return strconv.FormatFloat(float64(o.V), 'f', -1, 32)
}

var unsafeName = regexp.MustCompile(`[^\p{L}\p{N}_-]+`)

func safeFileName(user string) string {
	s := strings.Trim(unsafeName.ReplaceAllString(user, "_"), "_")
	if s == "" {
		s = "usuario"
	}
	return "openscale_" + s + ".csv"
}

func parseBirth(s string) (time.Time, error) {
	s = strings.TrimSpace(s)
	for _, layout := range []string{"2006-01-02", "02/01/2006", "2/1/2006", "02-01-2006"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t, nil
		}
	}
	return time.Time{}, errors.New("formato no válido; usa AAAA-MM-DD")
}

func parseSex(s string) (bool, error) {
	switch strings.ToUpper(strings.TrimSpace(s)) {
	case "H", "HOMBRE", "V", "VARON", "VARÓN", "MALE":
		return true, nil
	case "M", "MUJER", "F", "FEMALE":
		return false, nil
	}
	return false, errors.New("escribe M (mujer) o H (hombre)")
}

func parseHeight(s string) (float32, error) {
	v, err := strconv.ParseFloat(strings.Replace(strings.TrimSpace(s), ",", ".", 1), 32)
	if err != nil || v < 50 || v > 260 {
		return 0, errors.New("escribe la altura en centímetros, por ejemplo 172")
	}
	return float32(v), nil
}

func ask(cfg convertConfig, prompt string) (string, error) {
	fmt.Fprint(cfg.Out, prompt)
	line, err := cfg.In.ReadString('\n')
	if err != nil && (err != io.EOF || line == "") {
		return "", errors.New("no se recibió respuesta")
	}
	return strings.TrimSpace(line), nil
}

func askValid[T any](cfg convertConfig, prompt, def string, parse func(string) (T, error)) (T, error) {
	var zero T
	for i := 0; i < 3; i++ {
		ans, err := ask(cfg, prompt)
		if err != nil {
			return zero, err
		}
		if ans == "" {
			ans = def
		}
		v, perr := parse(ans)
		if perr == nil {
			return v, nil
		}
		fmt.Fprintf(cfg.Out, "    %v\n", perr)
	}
	return zero, errors.New("demasiados intentos")
}

type osUserResult struct {
	Name, File     string
	Rows           int
	Reliab         map[string]int
	AgeMin, AgeMax int
	Profile        osProfile
	First, Last    time.Time
}

func runOpenScale(cfg convertConfig) error {
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	if cfg.Loc == nil {
		cfg.Loc = time.Local
	}
	p := func(format string, a ...any) { fmt.Fprintf(cfg.Out, format+"\n", a...) }

	src := filepath.Join(cfg.Dir, "historial_completo.json")
	raw, err := os.ReadFile(src)
	if err != nil {
		return fmt.Errorf("no se encuentra %s: indica la carpeta de una exportación (s400_AAAA-MM-DD_HHMM)", src)
	}
	var doc struct {
		Records []json.RawMessage `json:"registros"`
	}
	if err = json.Unmarshal(raw, &doc); err != nil {
		return fmt.Errorf("historial_completo.json ilegible: %w", err)
	}

	byUser := map[string][]*Record{}
	var users []string
	usedFiles := map[string]bool{}
	for _, rr := range doc.Records {
		r, perr := parseRecord("", rr)
		if perr != nil || r.MS <= 0 {
			continue
		}
		k := r.userLabel()
		if _, ok := byUser[k]; !ok {
			users = append(users, k)
		}
		byUser[k] = append(byUser[k], r)
	}
	if len(users) == 0 {
		return errors.New("la exportación no contiene pesadas")
	}

	p("%s %s - preparar la importación en openScale", toolName, version)
	p("Copyright (C) 2026 ALIALAB. Software libre GPL-3.0-or-later, SIN NINGUNA GARANTÍA (ver LICENSE).")
	p("Exportación: %s", cfg.Dir)
	p("Fórmulas (las predeterminadas de openScale): ósea por regresión de impedancia, metabolismo basal Cunningham 1991.")
	p("")

	useFlags := len(users) == 1 && cfg.Birth != "" && cfg.Sex != ""
	var results []osUserResult
	for _, u := range users {
		recs := byUser[u]
		sort.SliceStable(recs, func(i, j int) bool { return recs[i].MS < recs[j].MS })

		defHeight := ""
		for i := len(recs) - 1; i >= 0 && defHeight == ""; i-- {
			if um, ok := recs[i].Fields["user"].(map[string]any); ok {
				if hv, ok := num(um["height"]); ok && hv > 0 {
					defHeight = strconv.FormatFloat(hv, 'f', -1, 64)
				}
			}
		}

		p("Usuario de Xiaomi \"%s\": %d pesadas", u, len(recs))
		var prof osProfile
		if useFlags {
			if prof.Birth, err = parseBirth(cfg.Birth); err != nil {
				return fmt.Errorf("-nacimiento: %v", err)
			}
			if prof.SexMale, err = parseSex(cfg.Sex); err != nil {
				return fmt.Errorf("-sexo: %v", err)
			}
			h := cfg.Height
			if h == "" {
				h = defHeight
			}
			if prof.Height, err = parseHeight(h); err != nil {
				return fmt.Errorf("-altura: %v", err)
			}
		} else {
			p("  Escribe los mismos datos que tiene su perfil en openScale (Intro sin fecha para omitir este usuario).")
			ans, err := ask(cfg, "  Fecha de nacimiento (AAAA-MM-DD): ")
			if err != nil {
				return err
			}
			if ans == "" {
				p("  Omitido.")
				p("")
				continue
			}
			if prof.Birth, err = parseBirth(ans); err != nil {
				if prof.Birth, err = askValid(cfg, "  Fecha de nacimiento (AAAA-MM-DD): ", "", parseBirth); err != nil {
					return err
				}
			}
			if prof.SexMale, err = askValid(cfg, "  Sexo (M = mujer, H = hombre): ", "", parseSex); err != nil {
				return err
			}
			hp := "  Altura en cm: "
			if defHeight != "" {
				hp = fmt.Sprintf("  Altura en cm [%s]: ", defHeight)
			}
			if prof.Height, err = askValid(cfg, hp, defHeight, parseHeight); err != nil {
				return err
			}
		}

		file := safeFileName(u)
		for n := 2; usedFiles[strings.ToUpper(file)]; n++ { // dos nombres que dan el mismo archivo
			file = strings.TrimSuffix(safeFileName(u), ".csv") + fmt.Sprintf("_%d.csv", n)
		}
		usedFiles[strings.ToUpper(file)] = true
		res, err := writeOpenScaleCSV(cfg, u, file, recs, prof)
		if err != nil {
			return err
		}
		results = append(results, res)
		p("  -> %s: %d pesadas (calidad según openScale: %s)", res.File, res.Rows, reliabSummary(res.Reliab))
		p("")
	}

	if len(results) == 0 {
		return errors.New("no se ha generado ningún archivo")
	}
	if err = writeOpenScaleReadme(cfg, results); err != nil {
		return err
	}
	p("Hecho. Instrucciones de importación en: %s", filepath.Join(cfg.Dir, "openscale_LEEME.txt"))
	return nil
}

var reliabLabels = []struct{ Key, Label string }{
	{"OK", "fiable"}, {"APPROXIMATE", "aproximada"}, {"UNRELIABLE", "no fiable, sin compartimentos"},
	{"NOT_AVAILABLE", "fuera de rango, solo peso"}, {"SIN_IMPEDANCIA", "sin impedancia, solo peso"},
}

func reliabSummary(m map[string]int) string {
	var parts []string
	for _, l := range reliabLabels {
		if m[l.Key] > 0 {
			parts = append(parts, fmt.Sprintf("%d %s", m[l.Key], l.Label))
		}
	}
	return strings.Join(parts, ", ")
}

func writeOpenScaleCSV(cfg convertConfig, user, file string, recs []*Record, prof osProfile) (osUserResult, error) {
	res := osUserResult{Name: user, File: file, Reliab: map[string]int{}, Profile: prof, AgeMin: 999}

	var sb strings.Builder
	w := csv.NewWriter(&sb)
	if err := w.Write(osColumns); err != nil {
		return res, err
	}

	var prevLow, prevHigh opt32
	havePrev := false
	for _, r := range recs {
		t := time.UnixMilli(r.MS).In(cfg.Loc)
		weight := tenths(r.Fields["weight"])
		if !weight.OK {
			continue
		}
		low := tenths(r.Fields["bodyRes"])
		high := tenths(r.Fields["bodyRes2"])
		hr := ""
		if v, ok := num(r.Fields["heartRate"]); ok && v > 0 {
			hr = strconv.Itoa(int(math.Round(v)))
		}

		by, bm, bd := prof.Birth.Date()
		age := ageOn(by, int(bm), bd, t.Year(), int(t.Month()), t.Day())
		if age < res.AgeMin {
			res.AgeMin = age
		}
		if age > res.AgeMax {
			res.AgeMax = age
		}

		row := map[string]string{
			"DATE":    t.Format("2006-01-02"),
			"TIME":    t.Format("15:04:05"),
			"WEIGHT":  f32s(weight),
			"COMMENT": osComment(),
		}
		if hr != "" {
			row["HEART_RATE"] = hr
		}

		if low.OK {
			// Igual que MiScaleS400Handler: sin banda alta se usa la baja para ambas.
			rHigh := low.V
			if high.OK {
				rHigh = high.V
			}
			c := s400Compute(s400Inputs{Age: age, SexMale: prof.SexMale, HeightCm: prof.Height,
				WeightKg: weight.V, RHighRaw: rHigh, RLowRaw: low.V}, true, true)
			res.Reliab[c.Reliability.String()]++

			row["IMPEDANCE_LOW"] = f32s(low)
			row["IMPEDANCE"] = f32s(high)
			row["BODY_FAT"] = f32s(c.BfPct)
			row["WATER"] = f32s(c.TbwPct)
			row["MUSCLE"] = f32s(c.SmmPct)
			row["BONE"] = f32s(c.BoneKg)
			row["LBM"] = f32s(c.FfmKg)
			row["VISCERAL_FAT"] = f32s(c.Vfi)
			row["BMR"] = f32s(c.BmrKcal)
			row["PROTEIN"] = f32s(c.ProteinPct)
			row["ECW"] = f32s(c.EcwPct)
			row["ICW"] = f32s(c.IcwPct)
			row["BCM"] = f32s(c.BcmKg)
			if havePrev {
				row["HYDRATION_SHIFT"] = f32s(hydrationShiftPct(low, high, prevLow, prevHigh))
			}
		} else {
			res.Reliab["SIN_IMPEDANCIA"]++
		}
		prevLow, prevHigh, havePrev = low, high, true

		line := make([]string, len(osColumns))
		for i, c := range osColumns {
			line[i] = row[c]
		}
		if err := w.Write(line); err != nil {
			return res, err
		}
		res.Rows++
		if res.First.IsZero() {
			res.First = t
		}
		res.Last = t
	}
	w.Flush()
	if err := w.Error(); err != nil {
		return res, err
	}
	if res.Rows == 0 {
		return res, fmt.Errorf("el usuario \"%s\" no tiene pesadas con peso", user)
	}
	if err := os.WriteFile(filepath.Join(cfg.Dir, res.File), []byte(sb.String()), 0o600); err != nil {
		return res, fmt.Errorf("no se pudo guardar %s: %w", res.File, err)
	}
	return res, nil
}

func writeOpenScaleReadme(cfg convertConfig, results []osUserResult) error {
	var b strings.Builder
	p := func(format string, a ...any) { fmt.Fprintf(&b, format+"\r\n", a...) }
	p("%s %s - importación del historial de Xiaomi en openScale", toolName, version)
	p("Generado el %s", cfg.Now().In(cfg.Loc).Format("2006-01-02 a las 15:04"))
	p("")
	p("CÁLCULO")
	p("  Composición calculada con las fórmulas de openScale 3.1.4 para la S400, con sus")
	p("  ajustes predeterminados: fórmula ósea por regresión de impedancia y metabolismo")
	p("  basal Cunningham 1991. Comprobado bit a bit contra el código original de openScale.")
	p("  Peso e impedancias se toman de Xiaomi en décimas, como los lee openScale de la báscula.")
	p("")
	for _, r := range results {
		sex := "mujer"
		if r.Profile.SexMale {
			sex = "hombre"
		}
		p("USUARIO \"%s\" -> %s", r.Name, r.File)
		p("  Perfil usado: nacimiento %s, %s, %s cm (edad %d-%d años en las pesadas)",
			r.Profile.Birth.Format("2006-01-02"), sex, strconv.FormatFloat(float64(r.Profile.Height), 'f', -1, 32), r.AgeMin, r.AgeMax)
		p("  %d pesadas del %s al %s", r.Rows, r.First.Format("2006-01-02"), r.Last.Format("2006-01-02"))
		p("  Calidad según openScale: %s", reliabSummary(r.Reliab))
		p("")
	}
	p("CÓMO IMPORTAR")
	p("  1. Haz antes al menos una pesada con openScale: así existen los tipos ECW, ICW, BCM")
	p("     y HYDRATION_SHIFT; si no, openScale omite esas columnas al importar.")
	p("  2. Copia el CSV al móvil por cable USB u otro medio privado (contiene datos de salud).")
	p("  3. En openScale: Ajustes > Gestión de datos > Importar mediciones (CSV), elige el")
	p("     usuario y el archivo.")
	p("  4. openScale ignora las pesadas que ya existan con la misma fecha y hora: repetir la")
	p("     importación no duplica nada, pero tampoco actualiza las ya importadas.")
	p("  Los valores van en kg, %% y kcal: deja esas unidades en Ajustes > Tipos de medición.")
	p("  Cada pesada importada lleva el comentario \"%s\".", osComment())
	p("")
	p("CALIDAD SEGÚN OPENSCALE (clasificación interna; la app no la muestra)")
	p("  fiable / aproximada: se guardan todos los valores, como en una pesada en directo.")
	p("    \"aproximada\" indica que el cociente entre las dos frecuencias o el agua corporal")
	p("    quedan fuera del rango típico de población; es habitual en básculas de pie.")
	p("  no fiable: las dos impedancias casi iguales (mal contacto); openScale guarda peso,")
	p("    hueso, grasa visceral y metabolismo, pero no grasa, agua ni músculo.")
	p("  fuera de rango: edad, altura, peso o impedancia fuera de lo que admiten las fórmulas.")
	p("")
	p("DIFERENCIAS CON UNA PESADA EN DIRECTO")
	p("  - Las pesadas sin impedancia (con calcetines) se importan solo con peso y pulso;")
	p("    openScale en directo no llega a guardarlas.")
	p("  - El cambio de hidratación de la primera pesada importada queda vacío (no hay anterior).")
	return os.WriteFile(filepath.Join(cfg.Dir, "openscale_LEEME.txt"), []byte(b.String()), 0o644)
}
