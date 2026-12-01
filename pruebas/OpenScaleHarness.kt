// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 ALIALAB
// Ejecuta el cálculo ORIGINAL de openScale (S400BodyComposition.kt, sin modificar) sobre
// los casos de casos_openscale.py y escribe cada resultado en bits, para comparar con
// openscale_diff_test.go. Ver docs/DESARROLLO.md, apartado Pruebas.
import com.health.openscale.core.bluetooth.libs.*
import java.io.File

fun b(f: Float?): String = if (f == null) "null" else String.format("%08x", java.lang.Float.floatToRawIntBits(f))

fun main(args: Array<String>) {
    val out = StringBuilder()
    File(args[0]).forEachLine { line ->
        if (line.isBlank()) return@forEachLine
        val p = line.split(",")
        val r = S400BodyComposition.compute(
            S400Inputs(p[0].toInt(), p[1] == "1", p[2].toFloat(), p[3].toFloat(), p[4].toFloat(), p[5].toFloat()),
            if (p[6] == "1") BoneFormula.MI_LEGACY else BoneFormula.HEYMSFIELD,
            if (p[7] == "1") BmrFormula.CUNNINGHAM_1991 else BmrFormula.CUNNINGHAM_1980,
        )
        out.append(listOf(
            b(r.weightKg), b(r.bmi), b(r.tbwKg), b(r.tbwPct), b(r.ecwKg), b(r.ecwPct), b(r.icwKg), b(r.icwPct),
            b(r.ecwTbwRatio), b(r.ffmKg), b(r.ffmPct), b(r.bfKg), b(r.bfPct), b(r.smmKg), b(r.smmPct), b(r.boneKg),
            b(r.vfi), b(r.bmrKcal), b(r.bcmKg), b(r.proteinKg), b(r.proteinPct), b(r.slmKg), b(r.r0RinfRatio),
            r.reliability.name, r.labelSwapApplied.toString()
        ).joinToString(",")).append('\n')
    }
    File(args[1]).writeText(out.toString())

    val hy = StringBuilder()
    fun f(s: String): Float? = if (s == "null") null else s.toFloat()
    File(args[2]).forEachLine { line ->
        if (line.isBlank()) return@forEachLine
        val p = line.split(",")
        hy.append(b(S400HydrationShift.shiftPct(f(p[0]), f(p[1]), f(p[2]), f(p[3])))).append('\n')
    }
    File(args[3]).writeText(hy.toString())
}
