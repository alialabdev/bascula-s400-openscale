// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 ALIALAB

package main

// Conversión del historial y escritura de los archivos de salida.

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// Record es una pesada del historial, con el registro original de Xiaomi intacto.
type Record struct {
	Server  string
	Raw     map[string]json.RawMessage // registro original
	DataRaw json.RawMessage            // campo "data" convertido a JSON (si era JSON válido)
	Fields  map[string]any             // valores de "data" (y de "bodyResData", si existe)
	When    time.Time
	MS      int64
	User    string
	Account string
	Source  string
}

func parseRecord(server string, raw json.RawMessage) (*Record, error) {
	r := &Record{Server: server, Fields: map[string]any{}}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	if err := dec.Decode(&r.Raw); err != nil {
		return nil, err
	}

	var createTime int64
	if v, ok := r.Raw["createTime"]; ok {
		createTime, _ = strconv.ParseInt(rawText(v), 10, 64)
	}
	r.Account = rawText(r.Raw["accountId"])
	r.Source = rawText(r.Raw["fromSource"])

	// "data" es un texto que contiene JSON con los valores de la pesada.
	// En la nube viene como texto; en historial_completo.json ya está como objeto.
	var dataStr string
	if v, ok := r.Raw["data"]; ok {
		if json.Unmarshal(v, &dataStr) == nil && json.Valid([]byte(dataStr)) {
			r.DataRaw = json.RawMessage(dataStr)
		} else if t := bytes.TrimSpace(v); len(t) > 0 && t[0] == '{' {
			r.DataRaw = json.RawMessage(t)
		}
	}
	if r.DataRaw != nil {
		d := json.NewDecoder(bytes.NewReader(r.DataRaw))
		d.UseNumber()
		_ = d.Decode(&r.Fields)
	}
	// Algunos registros guardan la composición corporal en "bodyResData" (otro texto con JSON).
	if s, ok := r.Fields["bodyResData"].(string); ok && json.Valid([]byte(s)) {
		var extra map[string]any
		d := json.NewDecoder(strings.NewReader(s))
		d.UseNumber()
		if d.Decode(&extra) == nil {
			for k, v := range extra {
				if _, exists := r.Fields[k]; !exists {
					r.Fields[k] = v
				}
			}
		}
	}

	if u, ok := r.Fields["user"].(map[string]any); ok {
		if n, ok := u["name"].(string); ok {
			r.User = n
		}
	}

	// Fecha: createTime (ms). SmartScaleConnect usa "time" para los registros de tipo 3.
	r.MS = createTime
	if r.Source == "3" || r.MS <= 0 {
		if t, err := strconv.ParseInt(fmt.Sprint(r.Fields["time"]), 10, 64); err == nil && t > 0 {
			if t < 1e11 { // viene en segundos
				t *= 1000
			}
			r.MS = t
		}
	}
	if r.MS > 0 {
		r.When = time.UnixMilli(r.MS)
	}
	return r, nil
}

func (r *Record) userLabel() string {
	if u := cleanText(r.User); u != "" {
		return u
	}
	if r.Account != "" && r.Account != "0" {
		return "cuenta " + cleanText(r.Account)
	}
	return "(sin nombre)"
}

// ---------------------------------------------------------------------------
// CSV para Excel en español: separador ";", coma decimal y UTF-8 con BOM.

var csvColumns = []struct{ Head, Key string }{
	{"peso_kg", "weight"},
	{"imc", "bmi"},
	{"grasa_pct", "bfp"},
	{"masa_grasa_kg", "bfm"},
	{"agua_pct", "bwp"},
	{"masa_agua_kg", "bwm"},
	{"musculo_kg", "slm"},
	{"musculo_pct", "slp"},
	{"musculo_esqueletico_kg", "smm"},
	{"masa_magra_kg", "ffm"},
	{"masa_osea_kg", "bmc"},
	{"proteina_kg", "pm"},
	{"proteina_pct", "pp"},
	{"grasa_visceral", "vfl"},
	{"metabolismo_basal_kcal", "bmr"},
	{"edad_metabolica", "ma"},
	{"puntuacion", "sbc"},
	{"tipo_cuerpo", "bt"},
	{"pulso_bpm", "heartRate"},
	{"impedancia_1", "bodyRes"},
	{"impedancia_2", "bodyRes2"},
}

// excelNumber convierte un valor a texto con coma decimal; los textos no numéricos se dejan igual.
// csvSafe evita que Excel interprete como fórmula un texto que empiece por =, +, -, @,
// tabulador o retorno (por ejemplo, un nombre de usuario de la báscula). Los números
// válidos, también los negativos, no se tocan.
func csvSafe(s string) string {
	s = cleanText(s)
	if plainNumber.MatchString(s) {
		return s
	}
	// Excel ignora los espacios y caracteres invisibles del principio: se mira el primero visible.
	t := strings.TrimLeftFunc(s, func(r rune) bool { return unicode.IsSpace(r) || unicode.Is(unicode.Cf, r) })
	if t != "" && strings.ContainsRune("=+-@", rune(t[0])) {
		return "'" + s
	}
	return s
}

// plainNumber: número decimal simple (con punto o coma), lo único que se deja empezar por "-".
var plainNumber = regexp.MustCompile(`^-?[0-9]+([.,][0-9]+)?$`)

func excelNumber(v any) string {
	var s string
	switch x := v.(type) {
	case nil:
		return ""
	case json.Number:
		s = x.String()
	case string:
		s = strings.TrimSpace(x)
	case float64:
		s = strconv.FormatFloat(x, 'f', -1, 64)
	case bool:
		if x {
			return "1"
		}
		return "0"
	case map[string]any, []any:
		return ""
	default:
		s = fmt.Sprint(x)
	}
	if f, err := strconv.ParseFloat(s, 64); err != nil {
		return s
	} else if math.IsNaN(f) || math.IsInf(f, 0) {
		return ""
	}
	if strings.ContainsAny(s, "eE") { // notación científica -> decimal normal
		f, _ := strconv.ParseFloat(s, 64)
		s = strconv.FormatFloat(f, 'f', -1, 64)
	}
	return strings.Replace(s, ".", ",", 1)
}

func writeCSV(path string, recs []*Record) error {
	var buf bytes.Buffer
	buf.WriteString("\xEF\xBB\xBF") // BOM: Excel reconoce el UTF-8
	w := csv.NewWriter(&buf)
	w.Comma = ';'
	w.UseCRLF = true

	head := []string{"fecha_hora", "marca_tiempo_ms", "usuario", "cuenta"}
	for _, c := range csvColumns {
		head = append(head, c.Head)
	}
	head = append(head, "altura_cm", "origen", "tipo_registro")
	if err := w.Write(head); err != nil {
		return err
	}

	for _, r := range recs {
		date := ""
		if !r.When.IsZero() {
			date = r.When.In(time.Local).Format("2006-01-02 15:04:05")
		}
		row := []string{date, strconv.FormatInt(r.MS, 10), r.User, r.Account}
		for _, c := range csvColumns {
			row = append(row, excelNumber(r.Fields[c.Key]))
		}
		height := ""
		if u, ok := r.Fields["user"].(map[string]any); ok {
			height = excelNumber(u["height"])
		}
		origin, _ := r.Fields["reportFrom"].(string)
		row = append(row, height, origin, r.Source)
		for i := range row {
			row[i] = csvSafe(row[i])
		}
		if err := w.Write(row); err != nil {
			return err
		}
	}
	w.Flush()
	if err := w.Error(); err != nil {
		return err
	}
	return os.WriteFile(path, buf.Bytes(), 0o600)
}

// ---------------------------------------------------------------------------
// JSON

func writeJSON(path string, v any) error {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(v); err != nil {
		return err
	}
	return os.WriteFile(path, buf.Bytes(), 0o600)
}

type scaleRef struct {
	Server string `json:"servidor"`
	Model  string `json:"modelo"`
	Name   string `json:"nombre"`
}

func fullHistoryDoc(now time.Time, scales []scaleRef, recs []*Record) any {
	out := make([]map[string]json.RawMessage, 0, len(recs))
	for _, r := range recs {
		m := make(map[string]json.RawMessage, len(r.Raw)+1)
		for k, v := range r.Raw {
			m[k] = v
		}
		if r.DataRaw != nil {
			m["data"] = r.DataRaw // el texto JSON de "data" se guarda ya como objeto
		}
		srv, _ := json.Marshal(r.Server)
		m["servidor"] = srv
		out = append(out, m)
	}
	return struct {
		Exported string                       `json:"exportado"`
		Tool     string                       `json:"herramienta"`
		Note     string                       `json:"nota"`
		Scales   []scaleRef                   `json:"basculas"`
		Total    int                          `json:"total_registros"`
		Records  []map[string]json.RawMessage `json:"registros"`
	}{
		Exported: now.Format(time.RFC3339),
		Tool:     toolName + " " + version,
		Note:     "Registros tal como los devuelve la nube de Xiaomi; el campo data se ha convertido de texto a objeto JSON sin cambiar nada. createTime en milisegundos desde 1970 (UTC).",
		Scales:   scales,
		Total:    len(recs),
		Records:  out,
	}
}

// ---------------------------------------------------------------------------
// Resumen por usuario

type userSummary struct {
	Name        string
	Count       int
	First, Last time.Time
}

func summarize(recs []*Record) []userSummary {
	idx := map[string]*userSummary{}
	var order []string
	for _, r := range recs {
		k := r.userLabel()
		u, ok := idx[k]
		if !ok {
			u = &userSummary{Name: k}
			idx[k] = u
			order = append(order, k)
		}
		u.Count++
		if !r.When.IsZero() {
			if u.First.IsZero() || r.When.Before(u.First) {
				u.First = r.When
			}
			if r.When.After(u.Last) {
				u.Last = r.When
			}
		}
	}
	out := make([]userSummary, 0, len(order))
	for _, k := range order {
		out = append(out, *idx[k])
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Count > out[j].Count })
	return out
}

func (u userSummary) String() string {
	d := func(t time.Time) string {
		if t.IsZero() {
			return "?"
		}
		return t.In(time.Local).Format("2006-01-02")
	}
	return fmt.Sprintf("%s: %d pesadas (del %s al %s)", u.Name, u.Count, d(u.First), d(u.Last))
}

func maskKey(k string) string {
	if len(k) <= 8 {
		return strings.Repeat("*", len(k))
	}
	return k[:4] + "..." + k[len(k)-4:]
}

// ---------------------------------------------------------------------------
// LEEME.txt

func writeReadme(path string, now time.Time, scales []Scale, recs []*Record, sums []userSummary, partial bool) error {
	var b strings.Builder
	p := func(format string, a ...any) { fmt.Fprintf(&b, format+"\r\n", a...) }

	p("%s %s - copia de seguridad de la báscula Xiaomi", toolName, version)
	p("Exportado el %s", now.In(time.Local).Format("2006-01-02 a las 15:04"))
	p("")
	if partial {
		p("ATENCIÓN: la descarga del historial NO terminó bien. Los archivos contienen solo")
		p("las pesadas descargadas antes del error (ver diagnostico.txt).")
		p("")
	}
	p("BÁSCULAS")
	for _, s := range scales {
		p("  - \"%s\" (%s), servidor %s, BLE key %s", s.Name, cleanText(s.Model), s.Server, yesNo(s.BLEKey != ""))
	}
	p("")
	p("HISTORIAL: %d pesadas en total", len(recs))
	for _, u := range sums {
		p("  - %s", u)
	}
	p("")
	p("ARCHIVOS")
	p("  bascula.json             Datos de la báscula y su BLE key (clave de cifrado Bluetooth).")
	p("                           Trátalo como una contraseña: no lo compartas ni lo subas a la nube.")
	p("  historial_completo.json  Todas las pesadas tal como las guarda Xiaomi, sin perder nada")
	p("                           (incluye impedancias y perfil de cada usuario). Es el original")
	p("                           para cualquier análisis futuro.")
	p("  historial.csv            Una fila por pesada, para abrir con doble clic en Excel.")
	p("  diagnostico.txt          Pasos del programa, sin contraseñas, claves ni datos personales.")
	p("")
	p("Los archivos contienen datos de salud de varias personas: guárdalos en un sitio privado.")
	p("")
	p("USAR LA BÁSCULA CON OPENSCALE")
	p("  1. Abre bascula.json con el Bloc de notas y copia el valor de \"ble_key\" (sin las")
	p("     comillas). Pégalo en openScale cuando, al añadir la báscula, te pida la clave.")
	p("  2. Para pasar este historial a openScale, haz antes una pesada con openScale y luego")
	p("     arrastra esta carpeta encima de s400export.exe.")
	p("")
	p("COMPROBACIONES")
	p("  1. Si ya habías sacado la BLE key con otra herramienta, comprueba que coincide con la de bascula.json.")
	p("  2. El número de pesadas y 2-3 pesadas concretas de cada usuario coinciden con Xiaomi Home.")
	p("  3. Las columnas impedancia_1 e impedancia_2 del CSV tienen valores en las pesadas descalzo.")
	p("")
	p("Para repetir la copia (por ejemplo, tras resetear la báscula) vuelve a ejecutar")
	p("%s.exe: cada ejecución crea una carpeta nueva y nunca borra las anteriores.", toolName)
	p("")
	p("s400export es software libre (GPL-3.0-or-later): https://github.com/alialabdev/bascula-s400-openscale")
	p("Basado en openScale (GPL-3.0-or-later), Xiaomi-cloud-tokens-extractor (Piotr Machowski)")
	p("y SmartScaleConnect (Alexey Khit), estos dos con licencia MIT.")
	return os.WriteFile(path, []byte(b.String()), 0o644)
}

// newOutDir crea la carpeta de salida s400_AAAA-MM-DD_HHMM (con sufijo si ya existe).
func newOutDir(base string, now time.Time) (string, error) {
	name := "s400_" + now.In(time.Local).Format("2006-01-02_1504")
	dir := filepath.Join(base, name)
	for i := 2; ; i++ {
		err := os.Mkdir(dir, 0o700)
		if err == nil {
			return dir, nil
		}
		if !os.IsExist(err) {
			return "", err
		}
		dir = filepath.Join(base, fmt.Sprintf("%s_%d", name, i))
	}
}
