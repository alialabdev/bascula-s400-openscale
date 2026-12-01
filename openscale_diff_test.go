// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 ALIALAB

package main

// Comparación con el código ORIGINAL de openScale (S400BodyComposition.kt compilado
// con kotlinc y ejecutado con pruebas/OpenScaleHarness.kt). Se ejecuta si existen
// las variables OPENSCALE_DIFF_DIR (carpeta con inputs.csv, expected.csv,
// hydration.csv e hydration_expected.csv).

import (
	"bufio"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func bitsOf(o opt32) string {
	if !o.OK {
		return "null"
	}
	return fmt.Sprintf("%08x", math.Float32bits(o.V))
}

func readLines(t *testing.T, path string) []string {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var out []string
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for sc.Scan() {
		if strings.TrimSpace(sc.Text()) != "" {
			out = append(out, sc.Text())
		}
	}
	return out
}

func parse32(t *testing.T, s string) float32 {
	v, err := strconv.ParseFloat(s, 32)
	if err != nil {
		t.Fatalf("%q: %v", s, err)
	}
	return float32(v)
}

var diffFields = []string{"weightKg", "bmi", "tbwKg", "tbwPct", "ecwKg", "ecwPct", "icwKg", "icwPct",
	"ecwTbwRatio", "ffmKg", "ffmPct", "bfKg", "bfPct", "smmKg", "smmPct", "boneKg", "vfi", "bmrKcal",
	"bcmKg", "proteinKg", "proteinPct", "slmKg", "r0RinfRatio", "reliability", "labelSwap"}

func TestDifferentialAgainstOpenScale(t *testing.T) {
	dir := os.Getenv("OPENSCALE_DIFF_DIR")
	if dir == "" {
		t.Skip("OPENSCALE_DIFF_DIR no definido")
	}
	inputs := readLines(t, filepath.Join(dir, "inputs.csv"))
	expected := readLines(t, filepath.Join(dir, "expected.csv"))
	if len(inputs) != len(expected) || len(inputs) == 0 {
		t.Fatalf("%d entradas, %d resultados", len(inputs), len(expected))
	}

	mismatchByField := map[string]int{}
	rowsWithDiff := 0
	shown := 0
	reliab := map[string]int{}
	for i, line := range inputs {
		p := strings.Split(line, ",")
		age, _ := strconv.Atoi(p[0])
		in := s400Inputs{Age: age, SexMale: p[1] == "1", HeightCm: parse32(t, p[2]), WeightKg: parse32(t, p[3]),
			RHighRaw: parse32(t, p[4]), RLowRaw: parse32(t, p[5])}
		r := s400Compute(in, p[6] == "1", p[7] == "1")
		got := []string{
			bitsOf(some(r.WeightKg)), bitsOf(some(r.BMI)), bitsOf(r.TbwKg), bitsOf(r.TbwPct), bitsOf(r.EcwKg),
			bitsOf(r.EcwPct), bitsOf(r.IcwKg), bitsOf(r.IcwPct), bitsOf(r.EcwTbwRatio), bitsOf(r.FfmKg),
			bitsOf(r.FfmPct), bitsOf(r.BfKg), bitsOf(r.BfPct), bitsOf(r.SmmKg), bitsOf(r.SmmPct), bitsOf(r.BoneKg),
			bitsOf(r.Vfi), bitsOf(r.BmrKcal), bitsOf(r.BcmKg), bitsOf(r.ProteinKg), bitsOf(r.ProteinPct),
			bitsOf(r.SlmKg), bitsOf(r.R0RinfRatio), r.Reliability.String(), strconv.FormatBool(r.LabelSwapApplied),
		}
		want := strings.Split(expected[i], ",")
		reliab[want[23]]++
		diff := false
		for k := range diffFields {
			if got[k] != want[k] {
				mismatchByField[diffFields[k]]++
				diff = true
			}
		}
		if diff {
			rowsWithDiff++
			if shown < 10 {
				shown++
				t.Logf("diferencia en %q\n  go: %v\n  kt: %v", line, got, want)
			}
		}
	}
	t.Logf("casos: %d, idénticos bit a bit: %d, con diferencias: %d", len(inputs), len(inputs)-rowsWithDiff, rowsWithDiff)
	t.Logf("fiabilidad en los casos: %v", reliab)
	if rowsWithDiff > 0 {
		t.Errorf("campos con diferencias: %v", mismatchByField)
	}

	hin := readLines(t, filepath.Join(dir, "hydration.csv"))
	hexp := readLines(t, filepath.Join(dir, "hydration_expected.csv"))
	hdiff := 0
	opt := func(s string) opt32 {
		if s == "null" {
			return none
		}
		return some(parse32(t, s))
	}
	for i, line := range hin {
		p := strings.Split(line, ",")
		got := bitsOf(hydrationShiftPct(opt(p[0]), opt(p[1]), opt(p[2]), opt(p[3])))
		if got != hexp[i] {
			hdiff++
			if hdiff <= 5 {
				t.Logf("hidratación %q: go %s, kt %s", line, got, hexp[i])
			}
		}
	}
	t.Logf("hidratación: %d casos, %d diferencias", len(hin), hdiff)
	if hdiff > 0 {
		t.Errorf("%d diferencias en el cambio de hidratación", hdiff)
	}
}
