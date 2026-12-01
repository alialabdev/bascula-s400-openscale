// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 ALIALAB

package main

// Pruebas del modo -openscale: parte de una exportación real generada por el flujo
// completo (contra el Xiaomi simulado) y comprueba el CSV con las reglas del
// importador de openScale (ImportExportUseCases.importUserFromCsv).

import (
	"bufio"
	"bytes"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// importRow reproduce lo que hace el importador de openScale con una fila.
type importedRow struct {
	When   time.Time
	Floats map[string]float32
	Ints   map[string]int
	Text   map[string]string
}

var osIntCols = map[string]bool{"HEART_RATE": true}
var osTextCols = map[string]bool{"COMMENT": true}

func simulateOpenScaleImport(t *testing.T, path string, loc *time.Location) []importedRow {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.HasPrefix(raw, []byte("\xEF\xBB\xBF")) {
		t.Fatalf("%s empieza con BOM: openScale no reconocería la columna DATE", filepath.Base(path))
	}
	rows, err := csv.NewReader(bytes.NewReader(raw)).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	header := rows[0]
	if strings.Join(header, ",") != strings.Join(osColumns, ",") {
		t.Fatalf("cabecera %v", header)
	}
	var out []importedRow
	for i, r := range rows[1:] {
		d, err := time.ParseInLocation("2006-01-02", r[0], loc)
		if err != nil {
			t.Errorf("fila %d: fecha %q no ISO", i+1, r[0])
			continue
		}
		tm, err := time.Parse("15:04:05", r[1])
		if err != nil {
			t.Errorf("fila %d: hora %q no ISO", i+1, r[1])
			continue
		}
		ir := importedRow{
			When:   time.Date(d.Year(), d.Month(), d.Day(), tm.Hour(), tm.Minute(), tm.Second(), 0, loc),
			Floats: map[string]float32{}, Ints: map[string]int{}, Text: map[string]string{},
		}
		for c := 2; c < len(header); c++ {
			v := r[c]
			if v == "" {
				continue
			}
			name := header[c]
			switch {
			case osTextCols[name]:
				ir.Text[name] = v
			case osIntCols[name]:
				n, err := strconv.Atoi(v)
				if err != nil {
					t.Errorf("fila %d: %s=%q no es entero", i+1, name, v)
				} else if n != 0 {
					ir.Ints[name] = n
				}
			default:
				f, err := strconv.ParseFloat(v, 32)
				if err != nil || strings.ContainsAny(v, ",eE") {
					t.Errorf("fila %d: %s=%q no es un número con punto decimal", i+1, name, v)
				} else if f != 0 {
					ir.Floats[name] = float32(f)
				}
			}
		}
		out = append(out, ir)
	}
	return out
}

func TestOpenScaleConversion(t *testing.T) {
	madrid, err := time.LoadLocation("Europe/Madrid")
	if err != nil {
		t.Fatal(err)
	}
	f := newFake(t)
	dir, _, err := runFake(t, f)
	if err != nil {
		t.Fatal(err)
	}

	// ALIALAB: fecha, sexo y altura por defecto; Bea: otra altura; Carlos: omitido.
	answers := "1980-05-17\nM\n\n" + "02/01/1990\nH\n175,5\n" + "\n"
	var out bytes.Buffer
	err = runOpenScale(convertConfig{Dir: dir, Out: &out, In: bufio.NewReader(strings.NewReader(answers)),
		Now: time.Now, Loc: madrid})
	if err != nil {
		t.Fatalf("%v\n%s", err, out.String())
	}
	t.Logf("consola:\n%s", out.String())

	entries, _ := os.ReadDir(dir)
	var names []string
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), "openscale") {
			names = append(names, e.Name())
		}
	}
	if strings.Join(names, ",") != "openscale_ALIALAB.csv,openscale_Bea.csv,openscale_LEEME.txt" {
		t.Fatalf("archivos: %v", names)
	}

	// Registros originales por usuario, en orden.
	byUser := map[string][]map[string]any{}
	for _, r := range f.records {
		var d map[string]any
		_ = json.Unmarshal([]byte(r["data"].(string)), &d)
		name := d["user"].(map[string]any)["name"].(string)
		byUser[name] = append(byUser[name], map[string]any{"item": r, "data": d})
	}

	check := func(user string, birth [3]int, male bool, height float32) {
		rows := simulateOpenScaleImport(t, filepath.Join(dir, "openscale_"+user+".csv"), madrid)
		src := byUser[user]
		if len(rows) != len(src) {
			t.Fatalf("%s: %d filas, esperadas %d", user, len(rows), len(src))
		}
		var prevLow, prevHigh opt32
		for i, row := range rows {
			item := src[i]["item"].(map[string]any)
			d := src[i]["data"].(map[string]any)
			ms := item["createTime"].(int64)
			if item["fromSource"] == 3 {
				ms, _ = strconv.ParseInt(d["time"].(string), 10, 64)
			}
			want := time.UnixMilli(ms).In(madrid).Truncate(time.Second)
			if !row.When.Equal(want) {
				t.Errorf("%s fila %d: hora %v, esperada %v", user, i, row.When, want)
			}
			if row.Text["COMMENT"] != "Importado de Xiaomi (s400export "+version+")" {
				t.Errorf("%s fila %d: comentario %q", user, i, row.Text["COMMENT"])
			}
			w := tenths(d["weight"])
			if row.Floats["WEIGHT"] != w.V {
				t.Errorf("%s fila %d: peso %v", user, i, row.Floats["WEIGHT"])
			}
			low, high := tenths(d["bodyRes"]), tenths(d["bodyRes2"])
			if !low.OK { // pesada con calcetines: solo peso
				if len(row.Floats) != 1 || len(row.Ints) != 0 {
					t.Errorf("%s fila %d: sin impedancia debería llevar solo el peso: %v %v", user, i, row.Floats, row.Ints)
				}
				prevLow, prevHigh = low, high
				continue
			}
			if row.Floats["IMPEDANCE_LOW"] != low.V || row.Floats["IMPEDANCE"] != high.V {
				t.Errorf("%s fila %d: impedancias %v/%v, esperadas bodyRes=%v (baja) y bodyRes2=%v (alta)",
					user, i, row.Floats["IMPEDANCE_LOW"], row.Floats["IMPEDANCE"], low.V, high.V)
			}
			if hr, ok := num(d["heartRate"]); ok && hr > 0 && row.Ints["HEART_RATE"] != int(hr) {
				t.Errorf("%s fila %d: pulso %v", user, i, row.Ints["HEART_RATE"])
			}
			age := ageOn(birth[0], birth[1], birth[2], row.When.Year(), int(row.When.Month()), row.When.Day())
			c := s400Compute(s400Inputs{Age: age, SexMale: male, HeightCm: height, WeightKg: w.V,
				RHighRaw: high.V, RLowRaw: low.V}, true, true)
			for col, o := range map[string]opt32{"BODY_FAT": c.BfPct, "WATER": c.TbwPct, "MUSCLE": c.SmmPct,
				"BONE": c.BoneKg, "LBM": c.FfmKg, "VISCERAL_FAT": c.Vfi, "BMR": c.BmrKcal, "PROTEIN": c.ProteinPct,
				"ECW": c.EcwPct, "ICW": c.IcwPct, "BCM": c.BcmKg} {
				got, ok := row.Floats[col]
				if o.OK != ok || (ok && got != o.V) {
					t.Errorf("%s fila %d: %s = %v (%v), esperado %v (%v)", user, i, col, got, ok, o.V, o.OK)
				}
			}
			shift := hydrationShiftPct(low, high, prevLow, prevHigh)
			if i == 0 {
				shift = none
			}
			if got, ok := row.Floats["HYDRATION_SHIFT"]; (shift.OK && shift.V != 0) != ok || (ok && got != shift.V) {
				t.Errorf("%s fila %d: cambio de hidratación %v (%v), esperado %v (%v)", user, i, got, ok, shift.V, shift.OK)
			}
			prevLow, prevHigh = low, high
		}
	}
	check("ALIALAB", [3]int{1980, 5, 17}, false, 165)
	check("Bea", [3]int{1990, 1, 2}, true, 175.5)

	leeme, _ := os.ReadFile(filepath.Join(dir, "openscale_LEEME.txt"))
	for _, want := range []string{"nacimiento 1980-05-17, mujer, 165 cm", "nacimiento 1990-01-02, hombre, 175.5 cm",
		"Cunningham 1991", "Importar mediciones (CSV)"} {
		if !strings.Contains(string(leeme), want) {
			t.Errorf("openscale_LEEME.txt sin %q", want)
		}
	}
	if !strings.Contains(out.String(), "Omitido.") {
		t.Errorf("Carlos no se omitió")
	}
}

func TestOpenScaleConversionWithFlags(t *testing.T) {
	dir := t.TempDir()
	mk := func(ct int64, data string) map[string]any {
		return map[string]any{"createTime": ct, "fromSource": 2, "accountId": 7, "data": json.RawMessage(data)}
	}
	doc := map[string]any{"registros": []any{
		mk(1785000000000, `{"weight":80.1,"bodyRes":486,"bodyRes2":447,"heartRate":64,"user":{"name":"B.","height":176}}`),
		mk(1785086400000, `{"weight":80.3,"bodyRes":494,"bodyRes2":452.5,"heartRate":71,"user":{"name":"B.","height":176}}`),
	}}
	b, _ := json.Marshal(doc)
	if err := os.WriteFile(filepath.Join(dir, "historial_completo.json"), b, 0o600); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	err := runOpenScale(convertConfig{Dir: dir, Out: &out, In: bufio.NewReader(strings.NewReader("")),
		Birth: "1985-03-04", Sex: "h", Loc: time.UTC})
	if err != nil {
		t.Fatalf("%v\n%s", err, out.String())
	}
	rows := simulateOpenScaleImport(t, filepath.Join(dir, "openscale_B.csv"), time.UTC)
	if len(rows) != 2 || rows[0].Floats["WEIGHT"] != float32(801)/10 || rows[1].Floats["IMPEDANCE"] != float32(4525)/10 ||
		rows[0].Ints["HEART_RATE"] != 64 || rows[1].Floats["HYDRATION_SHIFT"] == 0 {
		t.Errorf("filas: %+v", rows)
	}
	if _, ok := rows[0].Floats["BODY_FAT"]; !ok {
		t.Errorf("sin composición: %+v", rows[0])
	}
	t.Logf("consola:\n%s", out.String())
}

func TestOpenScaleHelpers(t *testing.T) {
	for in, want := range map[string]string{"A.": "openscale_A.csv", "Alia M.": "openscale_Alia_M.csv", "...": "openscale_usuario.csv", "José": "openscale_José.csv"} {
		if got := safeFileName(in); got != want {
			t.Errorf("safeFileName(%q) = %q, esperado %q", in, got, want)
		}
	}
	for _, s := range []string{"1980-05-17", "17/05/1980", "17-05-1980"} {
		if d, err := parseBirth(s); err != nil || d.Format("2006-01-02") != "1980-05-17" {
			t.Errorf("parseBirth(%q) = %v %v", s, d, err)
		}
	}
	for s, male := range map[string]bool{"M": false, "mujer": false, "H": true, "Hombre": true} {
		if got, err := parseSex(s); err != nil || got != male {
			t.Errorf("parseSex(%q) = %v %v", s, got, err)
		}
	}
	if _, err := parseSex("x"); err == nil {
		t.Errorf("parseSex acepta x")
	}
	if ageOn(1980, 5, 17, 2026, 5, 16) != 45 || ageOn(1980, 5, 17, 2026, 5, 17) != 46 {
		t.Errorf("ageOn")
	}
	if got := tenths(json.Number("80.1")); got.V != float32(801)/float32(10) {
		t.Errorf("tenths %v", got)
	}
	err := runOpenScale(convertConfig{Dir: t.TempDir(), Out: &bytes.Buffer{}, In: bufio.NewReader(strings.NewReader(""))})
	if err == nil || !strings.Contains(err.Error(), "historial_completo.json") {
		t.Errorf("carpeta vacía: %v", err)
	}
	_ = fmt.Sprint()
}
