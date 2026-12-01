// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 ALIALAB

package main

// Composición corporal de la S400 calculada exactamente como openScale.
//
// Traducción a Go de S400BodyComposition y S400HydrationShift de openScale 3.1.4,
// archivo android_app/app/src/main/java/com/health/openscale/core/bluetooth/libs/
// S400BodyComposition.kt (commit 35a67c7e, sha256 8c6cf75e…607c81):
//
//   openScale
//   Copyright (C) 2026 Dany Mestas
//   This program is free software: you can redistribute it and/or modify it under
//   the terms of the GNU General Public License as published by the Free Software
//   Foundation, either version 3 of the License, or (at your option) any later
//   version. This program is distributed in the hope that it will be useful, but
//   WITHOUT ANY WARRANTY; without even the implied warranty of MERCHANTABILITY or
//   FITNESS FOR A PARTICULAR PURPOSE. See the GNU General Public License for more
//   details. <https://www.gnu.org/licenses/>
//
// Traducción a Go y adaptaciones: ALIALAB, 2026-11-07 (ver el historial de cambios).
//
// Por ser una traducción de código GPL-3.0, s400export se distribuye desde la
// versión 1.1.0 bajo la GPL-3.0 o posterior (ver LICENSE y THIRD_PARTY_NOTICES.md).
//
// openScale calcula en Float (32 bits), así que aquí se usa float32 y se respeta
// el orden de cada operación para obtener los mismos resultados bit a bit. Las
// partes en Double del original (ajuste de Cole) se hacen en float64.
// Compilar para amd64 con el nivel por defecto (GOAMD64=v1): sin instrucciones
// FMA, Go redondea cada operación por separado, igual que la JVM.
// Se omite solo el contraste de Matthie (tbwCrossCheckDelta), que openScale
// calcula como diagnóstico pero no guarda.

import "math"

type osReliability int

const (
	relOK osReliability = iota
	relApproximate
	relUnreliable
	relNotAvailable
)

func (r osReliability) String() string {
	return [...]string{"OK", "APPROXIMATE", "UNRELIABLE", "NOT_AVAILABLE"}[r]
}

type s400Inputs struct {
	Age      int
	SexMale  bool
	HeightCm float32
	WeightKg float32
	RHighRaw float32 // ~250 kHz
	RLowRaw  float32 // ~50 kHz
}

// opt32 es un Float? de Kotlin.
type opt32 struct {
	V  float32
	OK bool
}

func some(v float32) opt32 { return opt32{v, true} }

var none = opt32{}

type s400Result struct {
	WeightKg, BMI         float32
	TbwKg, TbwPct         opt32
	EcwKg, EcwPct         opt32
	IcwKg, IcwPct         opt32
	EcwTbwRatio           opt32
	FfmKg, FfmPct         opt32
	BfKg, BfPct           opt32
	SmmKg, SmmPct         opt32
	BoneKg                opt32
	Vfi                   opt32
	BmrKcal               opt32
	BcmKg                 opt32
	ProteinKg, ProteinPct opt32
	SlmKg                 opt32
	R0RinfRatio           opt32
	Reliability           osReliability
	LabelSwapApplied      bool
}

const (
	footToFootCorrection = float32(1.00)

	kEcwM = float32(0.306)
	kEcwF = float32(0.316)

	coleAlphaM = float32(0.676)
	coleAlphaF = float32(0.664)
	coleFcKHzM = float32(40.0)
	coleFcKHzF = float32(48.0)

	bandLowKHz       = 50.0
	bandHighKHz      = 250.0
	r0RinfMaxBracket = 5.0

	r0RinfMeanM = float32(1.541)
	r0RinfSdM   = float32(0.057)
	r0RinfMeanF = float32(1.458)
	r0RinfSdF   = float32(0.047)

	deurenbergMargin = float32(12.0)
)

func abs32(x float32) float32 { return float32(math.Abs(float64(x))) }

func sqrt32(x float32) float32 { return float32(math.Sqrt(float64(x))) }

func coerce32(v, lo, hi float32) float32 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func in32(v, lo, hi float32) bool { return v >= lo && v <= hi }

// s400Compute = S400BodyComposition.compute(inputs, boneFormula, bmrFormula).
// boneLegacy: true = MI_LEGACY (regresión por impedancia), false = HEYMSFIELD.
// bmr1991: true = CUNNINGHAM_1991, false = CUNNINGHAM_1980.
func s400Compute(in s400Inputs, boneLegacy, bmr1991 bool) s400Result {
	w := in.WeightKg
	h := in.HeightCm
	var bmi float32
	if h > 0 {
		hm := float64(h / 100)
		bmi = w / float32(hm*hm) // (h / 100f).pow(2): Math.pow(x, 2.0) es exacto
	}

	if !withinValidationRange(in, bmi) {
		return s400Result{WeightKg: w, BMI: bmi, Reliability: relNotAvailable}
	}

	age := float32(in.Age)
	rHigh := in.RHighRaw
	rLow := in.RLowRaw
	labelSwap := rLow < rHigh
	if labelSwap {
		rHigh, rLow = rLow, rHigh
	}
	rHighRawAfterSwap := rHigh
	unreliableContact := abs32(rLow-rHigh)/rHigh < 0.01

	zLow := rLow * footToFootCorrection
	zHigh := rHigh * footToFootCorrection

	fc, alpha := coleFcKHzF, coleAlphaF
	if in.SexMale {
		fc, alpha = coleFcKHzM, coleAlphaM
	}
	cole, coleOK := invertCole(zLow, zHigh, fc, alpha)

	var sexM float32
	if in.SexMale {
		sexM = 1
	}
	ffmRaw := 0.340*(h*h/zLow) + 15.34*(h/100) + 0.273*w - 0.127*age + 4.56*sexM - 12.44
	tbwRaw := 0.732 * ffmRaw
	tbwLo, tbwHi := 0.35*w, 0.63*w
	if in.SexMale {
		tbwLo, tbwHi = 0.38*w, 0.68*w
	}

	bfPctRaw := ((w - ffmRaw) / w) * 100
	deurenbergBf := 1.20*bmi + 0.23*age - 10.8*sexM - 5.4
	bfPlausible := abs32(bfPctRaw-deurenbergBf) <= deurenbergMargin

	tbwOk := in32(tbwRaw, tbwLo, tbwHi) && bfPlausible
	tbw := none
	if tbwOk {
		tbw = some(tbwRaw)
	}

	kEcw := kEcwF
	if in.SexMale {
		kEcw = kEcwM
	}
	ecwRaw := none
	if coleOK {
		base := (h * h * sqrt32(w)) / cole.r0
		ecwRaw = some(kEcw * float32(math.Pow(float64(base), 2.0/3.0)))
	}

	rMean, rSd := r0RinfMeanF, r0RinfSdF
	if in.SexMale {
		rMean, rSd = r0RinfMeanM, r0RinfSdM
	}
	rTight := false
	if coleOK {
		rTight = abs32(cole.ratio-rMean)/rSd <= 2
	}

	ecwTbwRatio := none
	if tbw.OK && tbw.V > 0 && ecwRaw.OK {
		ecwTbwRatio = some(ecwRaw.V / tbw.V)
	}
	ratioOk := ecwTbwRatio.OK && in32(ecwTbwRatio.V, 0.30, 0.55)
	ecw := none
	if tbw.OK && ratioOk {
		ecw = ecwRaw
	}
	icw := none
	if tbw.OK && ecw.OK {
		icw = some(tbw.V - ecw.V)
	}

	ffm := none
	if tbw.OK {
		ffm = some(ffmRaw)
	}
	bfKg, bfPct := none, none
	if ffm.OK {
		bfKg = some(w - ffm.V)
		bfPct = some(bfPctRaw)
	}

	smmRaw := 0.401*(h*h/zLow) + 3.825*sexM - 0.071*age + 5.102
	smm := none
	if ffm.OK {
		smm = some(coerce32(smmRaw, 8, 75))
	}

	var bone float32
	if unreliableContact || !bfPlausible || !boneLegacy {
		bone = heymsfieldBone(w, in.SexMale)
	} else {
		bone = empiricalBone(h, w, in.Age, rHighRawAfterSwap, in.SexMale)
	}
	bone = coerce32(bone, 1.0, 6.0)

	vfiRaw := empiricalVfi(h, w, in.Age, in.SexMale)
	vfi := none
	if in32(vfiRaw, 1, 30) {
		vfi = some(vfiRaw)
	}

	var bmrFromFfm float32
	if ffm.OK && !unreliableContact {
		if bmr1991 {
			bmrFromFfm = 370 + 21.6*ffm.V
		} else {
			bmrFromFfm = 500 + 22.0*ffm.V
		}
	} else {
		s := float32(-161)
		if in.SexMale {
			s = 5
		}
		bmrFromFfm = 10*w + 6.25*h - 5*age + s
	}
	bmr := coerce32(bmrFromFfm, 800, 4000)

	bcm := none
	if icw.OK {
		bcm = some(coerce32(icw.V/0.70, 10, 60))
	}

	proteinKg, proteinPct, slmKg := none, none, none
	if ffm.OK {
		p := 0.20*ffm.V - bone
		if p < 0 {
			p = 0
		}
		proteinKg = some(p)
		proteinPct = some((p / w) * 100)
		s := ffm.V - bone
		if s < 0 {
			s = 0
		}
		slmKg = some(s)
	}

	rel := relOK
	switch {
	case unreliableContact:
		rel = relUnreliable
	case !tbwOk || !rTight:
		rel = relApproximate
	}

	pct := func(o opt32) opt32 {
		if !o.OK {
			return none
		}
		return some((o.V / w) * 100)
	}

	r := s400Result{
		WeightKg: w, BMI: bmi,
		BoneKg: some(bone), Vfi: vfi, BmrKcal: some(bmr),
		Reliability: rel, LabelSwapApplied: labelSwap,
	}
	if coleOK {
		r.R0RinfRatio = some(cole.ratio)
	}
	if rel != relUnreliable { // con contacto no fiable se suprimen los compartimentos
		r.TbwKg, r.TbwPct = tbw, pct(tbw)
		r.EcwKg, r.EcwPct = ecw, pct(ecw)
		r.IcwKg, r.IcwPct = icw, pct(icw)
		r.EcwTbwRatio = ecwTbwRatio
		r.FfmKg, r.FfmPct = ffm, pct(ffm)
		r.BfKg, r.BfPct = bfKg, bfPct
		r.SmmKg, r.SmmPct = smm, pct(smm)
		r.BcmKg = bcm
		r.ProteinKg, r.ProteinPct = proteinKg, proteinPct
		r.SlmKg = slmKg
	}
	return r
}

type coleFit struct{ r0, ratio float32 }

// coleMagnitude = |Z(f)| / R_INF del modelo de Cole con R_0/R_INF = r.
func coleMagnitude(r, fKHz, fcKHz, alpha float64) float64 {
	u := math.Pow(fKHz/fcKHz, alpha)
	quarterTurn := alpha * math.Pi / 2.0
	denomRe := 1.0 + u*math.Cos(quarterTurn)
	denomIm := u * math.Sin(quarterTurn)
	denomSq := denomRe*denomRe + denomIm*denomIm
	spread := r - 1.0
	return math.Hypot(1.0+spread*denomRe/denomSq, -spread*denomIm/denomSq)
}

// invertCole recupera R_0 a partir de las dos bandas por bisección.
func invertCole(zLow, zHigh, fcKHz, alpha float32) (coleFit, bool) {
	measured := float64(zLow / zHigh)
	if measured <= 1.0 {
		return coleFit{}, false
	}
	fc := float64(fcKHz)
	a := float64(alpha)
	bandRatio := func(r float64) float64 {
		return coleMagnitude(r, bandLowKHz, fc, a) / coleMagnitude(r, bandHighKHz, fc, a)
	}
	eps := 1e-9 // variable: suma en tiempo de ejecución, como en Kotlin
	lo := 1.0 + eps
	hi := r0RinfMaxBracket
	if bandRatio(hi) < measured {
		return coleFit{}, false
	}
	for i := 0; i < 60; i++ {
		mid := (lo + hi) / 2.0
		if bandRatio(mid) < measured {
			lo = mid
		} else {
			hi = mid
		}
	}
	ratio := (lo + hi) / 2.0
	rInf := float64(zLow) / coleMagnitude(ratio, bandLowKHz, fc, a)
	return coleFit{r0: float32(ratio * rInf), ratio: float32(ratio)}, true
}

func withinValidationRange(i s400Inputs, bmi float32) bool {
	return i.Age >= 18 && i.Age <= 120 &&
		in32(i.HeightCm, 100, 230) &&
		in32(i.WeightKg, 20, 250) &&
		in32(i.RHighRaw, 200, 1500) &&
		in32(i.RLowRaw, 200, 1500) &&
		in32(bmi, 12, 60)
}

func empiricalBone(h, w float32, age int, rHighRaw float32, sexMale bool) float32 {
	lbmCoeff := (h*9.058/100)*(h/100) + 0.32*w + 12.226 - 0.0068*rHighRaw - 0.0542*float32(age)
	base := float32(0.245691014)
	if sexMale {
		base = 0.18016894
	}
	boneRaw := -(base - 0.05158*lbmCoeff)
	if boneRaw > 2.2 {
		return boneRaw + 0.1
	}
	return boneRaw - 0.1
}

func heymsfieldBone(w float32, sexMale bool) float32 {
	if sexMale {
		return 0.041 * w
	}
	return 0.036 * w
}

func empiricalVfi(h, w float32, age int, sexMale bool) float32 {
	a := float32(age)
	if sexMale {
		if h < 1.6*w {
			return 305*w/(-(0.4*h-0.0826*h*h)+48) - 2.9 + 0.15*a
		}
		return -(0.143*h - (0.765-0.0015*h)*w) + 0.15*a - 5
	}
	return 500*w/(1.45*h+0.1158*h*h-120) - 6 + 0.07*a
}

// hydrationBandRatio = S400HydrationShift.bandRatio: |Z_50| / |Z_250| en cualquier orden.
func hydrationBandRatio(first, second opt32) opt32 {
	if !first.OK || !second.OK {
		return none
	}
	high := float32(math.Max(float64(first.V), float64(second.V)))
	low := float32(math.Min(float64(first.V), float64(second.V)))
	if low <= 0 || (high-low)/low < 0.01 {
		return none
	}
	return some(high / low)
}

// hydrationShiftPct = S400HydrationShift.shiftPct: cambio con signo, en %, respecto a la pesada anterior.
func hydrationShiftPct(curLow, curHigh, prevLow, prevHigh opt32) opt32 {
	cur := hydrationBandRatio(curLow, curHigh)
	if !cur.OK {
		return none
	}
	prev := hydrationBandRatio(prevLow, prevHigh)
	if !prev.OK {
		return none
	}
	return some((cur.V/prev.V - 1) * 100)
}

// ageOn = ScaleUser.getAge(fecha): años cumplidos.
func ageOn(birthY, birthM, birthD, y, m, d int) int {
	years := y - birthY
	if m < birthM || (m == birthM && d < birthD) {
		years--
	}
	return years
}
