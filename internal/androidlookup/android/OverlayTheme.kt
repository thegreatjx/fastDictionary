package dev.mygo

import android.content.Context
import android.content.res.ColorStateList
import android.graphics.Canvas
import android.graphics.Color
import android.graphics.ColorFilter
import android.graphics.Matrix
import android.graphics.Paint
import android.graphics.Path
import android.graphics.PixelFormat
import android.graphics.Rect
import android.graphics.RectF
import android.graphics.drawable.Drawable
import android.graphics.drawable.GradientDrawable
import android.graphics.drawable.RippleDrawable
import android.util.TypedValue
import kotlin.math.abs
import kotlin.math.acos
import kotlin.math.ceil
import kotlin.math.cos
import kotlin.math.sin
import kotlin.math.sqrt
import org.json.JSONObject

internal object OverlayTokens {
    const val FONT_POPUP_HEAD_SP = 24f
    const val FONT_SECTION_SP = 15f
    const val FONT_BODY_SP = 14f
    const val FONT_CONTROL_SP = 13f
    const val FONT_HELPER_SP = 12f
    const val FONT_MICRO_SP = 12f

    const val TOUCH_TARGET_DP = 48

    const val RADIUS_SM_DP = 6f
    const val RADIUS_TRACK_DP = 8f
    const val RADIUS_WINDOW_DP = 10f

    const val ENTRY_MODE_TILE = "tile"
    const val ENTRY_MODE_OFF = "off"
}

internal data class OverlayPalette(
    val id: String,
    val surface: Int,
    val surfaceElev: Int,
    val surfaceSubtle: Int,
    val surfaceHover: Int,
    val surfacePress: Int,
    val text: Int,
    val textSec: Int,
    val textMuted: Int,
    val borderHairline: Int,
    val borderSubtle: Int,
    val borderCtrl: Int,
    val accent: Int,
    val accentHover: Int,
    val accentPress: Int,
    val accentSoft: Int,
    val accentRing: Int,
    val accentText: Int,
    val danger: Int,
    val dangerSoft: Int,
    val success: Int,
    val warning: Int,
    val scrim: Int,
)

internal object OverlayThemes {
    // Single cold-start fallback palette matching Go theme.go "sky" exactly.
    val skyFallback = OverlayPalette(
        id = "sky",
        surface = Color.parseColor("#FFFFFF"),
        surfaceElev = Color.parseColor("#FFFFFF"),
        surfaceSubtle = Color.parseColor("#F1F4F9"),
        surfaceHover = Color.parseColor("#EDF1F6"),
        surfacePress = Color.parseColor("#E2E8F0"),
        text = Color.parseColor("#0F1419"),
        textSec = Color.parseColor("#3E4C5E"),
        textMuted = Color.parseColor("#56657A"),
        borderHairline = Color.parseColor("#E6EAF0"),
        borderSubtle = Color.parseColor("#DCE3EC"),
        borderCtrl = Color.parseColor("#CBD5E1"),
        accent = Color.parseColor("#1E4ED8"),
        accentHover = Color.parseColor("#163DB0"),
        accentPress = Color.parseColor("#112F8A"),
        accentSoft = Color.parseColor("#EBF0FD"),
        accentRing = Color.parseColor("#C7D6FA"),
        accentText = Color.parseColor("#FFFFFF"),
        danger = Color.parseColor("#C23B3B"),
        dangerSoft = Color.parseColor("#F9EBEB"),
        success = Color.parseColor("#1E7A4C"),
        warning = Color.parseColor("#6F4A03"),
        scrim = Color.parseColor("#300F1419"),
    )

    // Matches Go theme.go paper branch; surface/accentText never fall back to pure #FFFFFF.
    val paperFallback = OverlayPalette(
        id = "paper",
        surface = Color.parseColor("#FDFCF9"),
        surfaceElev = Color.parseColor("#FDFBF6"),
        surfaceSubtle = Color.parseColor("#F3F2ED"),
        surfaceHover = Color.parseColor("#F0EFE9"),
        surfacePress = Color.parseColor("#E6E3DA"),
        text = Color.parseColor("#1F1D1A"),
        textSec = Color.parseColor("#4B4741"),
        textMuted = Color.parseColor("#5F5B53"),
        borderHairline = Color.parseColor("#ECEAE3"),
        borderSubtle = Color.parseColor("#E3E0D7"),
        borderCtrl = Color.parseColor("#DCD8CE"),
        accent = Color.parseColor("#256155"),
        accentHover = Color.parseColor("#1D4E44"),
        accentPress = Color.parseColor("#163B33"),
        accentSoft = Color.parseColor("#E6F0ED"),
        accentRing = Color.parseColor("#B7D4CC"),
        accentText = Color.parseColor("#FDFCF9"),
        danger = Color.parseColor("#C23B3B"),
        dangerSoft = Color.parseColor("#F6E8E5"),
        success = Color.parseColor("#1E7A4C"),
        warning = Color.parseColor("#6F4A03"),
        scrim = Color.parseColor("#300F1419"),
    )

    fun fallbackFor(themeId: String?): OverlayPalette {
        val id = normalizeThemeId(themeId)
        return if (id == "paper") paperFallback else skyFallback.copy(id = id)
    }

    private fun nonWhitePaper(value: Int, fallback: Int): Int =
        if (value == Color.WHITE) fallback else value

    fun OverlayPalette.ensurePaperNoWhite(): OverlayPalette {
        if (id != "paper") return this
        val fb = paperFallback
        return copy(
            surface = nonWhitePaper(surface, fb.surface),
            surfaceElev = nonWhitePaper(surfaceElev, fb.surfaceElev),
            surfaceSubtle = nonWhitePaper(surfaceSubtle, fb.surfaceSubtle),
            surfaceHover = nonWhitePaper(surfaceHover, fb.surfaceHover),
            surfacePress = nonWhitePaper(surfacePress, fb.surfacePress),
            accentSoft = nonWhitePaper(accentSoft, fb.accentSoft),
            dangerSoft = nonWhitePaper(dangerSoft, fb.dangerSoft),
            accentText = nonWhitePaper(accentText, fb.accentText),
        )
    }

    fun normalizeThemeId(themeId: String?): String = when (themeId?.lowercase()?.trim()) {
        "mint" -> "mint"
        "violet", "plum" -> "violet"
        "coral" -> "coral"
        "paper" -> "paper"
        else -> "sky"
    }

    private fun parseColorOr(obj: JSONObject?, key: String, fallback: Int): Int {
        if (obj == null || !obj.has(key)) return fallback
        val raw = obj.optString(key, "").trim()
        if (raw.isEmpty()) return fallback
        return try {
            Color.parseColor(raw)
        } catch (_: IllegalArgumentException) {
            fallback
        }
    }

    fun parsePalette(themeId: String?, colors: JSONObject?): OverlayPalette {
        val id = normalizeThemeId(themeId)
        val base = fallbackFor(id)
        if (colors == null) return base.copy(id = id)
        val parsed = OverlayPalette(
            id = id,
            surface = parseColorOr(colors, "surface", base.surface),
            surfaceElev = parseColorOr(colors, "surfaceElev", base.surfaceElev),
            surfaceSubtle = parseColorOr(colors, "surfaceSubtle", base.surfaceSubtle),
            surfaceHover = parseColorOr(colors, "surfaceHover", base.surfaceHover),
            surfacePress = parseColorOr(colors, "surfacePress", base.surfacePress),
            text = parseColorOr(colors, "text", base.text),
            textSec = parseColorOr(colors, "textSec", base.textSec),
            textMuted = parseColorOr(colors, "textMuted", base.textMuted),
            borderHairline = parseColorOr(colors, "borderHairline", base.borderHairline),
            borderSubtle = parseColorOr(colors, "borderSubtle", base.borderSubtle),
            borderCtrl = parseColorOr(colors, "borderCtrl", base.borderCtrl),
            accent = parseColorOr(colors, "accent", base.accent),
            accentHover = parseColorOr(colors, "accentHover", base.accentHover),
            accentPress = parseColorOr(colors, "accentPress", base.accentPress),
            accentSoft = parseColorOr(colors, "accentSoft", base.accentSoft),
            accentRing = parseColorOr(colors, "accentRing", base.accentRing),
            accentText = parseColorOr(colors, "accentText", base.accentText),
            danger = parseColorOr(colors, "danger", base.danger),
            dangerSoft = parseColorOr(colors, "dangerSoft", base.dangerSoft),
            success = parseColorOr(colors, "success", base.success),
            warning = parseColorOr(colors, "warning", base.warning),
            scrim = parseColorOr(colors, "scrim", base.scrim),
        )
        return parsed.ensurePaperNoWhite()
    }

    fun parsePaletteJson(themeId: String?, rawJson: String?): OverlayPalette {
        if (rawJson.isNullOrBlank()) return fallbackFor(themeId)
        val obj = try {
            JSONObject(rawJson)
        } catch (_: Exception) {
            null
        }
        return parsePalette(themeId, obj)
    }
}

internal object OverlayPrefs {
    private const val PREF_NAME = "fastdict_overlay"
    private const val KEY_THEME = "theme"
    private const val KEY_COLORS_JSON = "colors_json"
    private const val KEY_TARGET_LANG = "target_lang"
    private const val KEY_TARGET_LABEL = "target_label"
    private const val KEY_ENGINE_MODE = "engine_mode"
    private const val KEY_PREFER_US = "prefer_us"
    private const val KEY_ENTRY_MODE = "overlay_entry_mode"

    private fun prefs(ctx: Context) =
        ctx.applicationContext.getSharedPreferences(PREF_NAME, Context.MODE_PRIVATE)

    fun loadTheme(ctx: Context): String =
        OverlayThemes.normalizeThemeId(prefs(ctx).getString(KEY_THEME, "sky"))

    fun loadColorsJson(ctx: Context): String? =
        prefs(ctx).getString(KEY_COLORS_JSON, null)

    fun loadTargetLang(ctx: Context): String =
        prefs(ctx).getString(KEY_TARGET_LANG, "zh-Hans") ?: "zh-Hans"

    fun loadTargetLabel(ctx: Context): String =
        prefs(ctx).getString(KEY_TARGET_LABEL, "简体中文") ?: "简体中文"

    fun loadEngineMode(ctx: Context): String =
        prefs(ctx).getString(KEY_ENGINE_MODE, "race") ?: "race"

    fun loadPreferUS(ctx: Context): Boolean = prefs(ctx).getBoolean(KEY_PREFER_US, true)

    fun normalizeEntryMode(raw: String?): String = when (raw?.lowercase()?.trim()) {
        OverlayTokens.ENTRY_MODE_OFF -> OverlayTokens.ENTRY_MODE_OFF
        else -> OverlayTokens.ENTRY_MODE_TILE
    }

    fun loadEntryMode(ctx: Context): String {
        val sp = prefs(ctx)
        val raw = sp.getString(KEY_ENTRY_MODE, OverlayTokens.ENTRY_MODE_TILE)
        val normalized = normalizeEntryMode(raw)
        if (raw != normalized) {
            sp.edit().putString(KEY_ENTRY_MODE, normalized).apply()
        }
        return normalized
    }

    fun saveEntryMode(ctx: Context, mode: String) {
        val normalized = normalizeEntryMode(mode)
        prefs(ctx).edit()
            .putString(KEY_ENTRY_MODE, normalized)
            .apply()
    }

    fun saveConfig(
        ctx: Context,
        theme: String,
        targetLang: String,
        targetLabel: String,
        engineMode: String,
        preferUS: Boolean,
        colorsJson: String?,
    ) {
        val ed = prefs(ctx).edit()
            .putString(KEY_THEME, OverlayThemes.normalizeThemeId(theme))
            .putString(KEY_TARGET_LANG, targetLang)
            .putString(KEY_TARGET_LABEL, targetLabel)
            .putString(KEY_ENGINE_MODE, engineMode)
            .putBoolean(KEY_PREFER_US, preferUS)
        if (!colorsJson.isNullOrBlank()) {
            ed.putString(KEY_COLORS_JSON, colorsJson)
        }
        ed.apply()
    }
}

internal fun Context.dp(value: Int): Int =
    TypedValue.applyDimension(TypedValue.COMPLEX_UNIT_DIP, value.toFloat(), resources.displayMetrics).toInt()

internal fun Context.dpF(value: Float): Float =
    TypedValue.applyDimension(TypedValue.COMPLEX_UNIT_DIP, value, resources.displayMetrics)

internal fun makeRoundedDrawable(
    ctx: Context,
    fillColor: Int,
    radiusDp: Float,
    strokeColor: Int = Color.TRANSPARENT,
    strokeWidthDp: Float = 0f,
): GradientDrawable = GradientDrawable().apply {
    shape = GradientDrawable.RECTANGLE
    cornerRadius = ctx.dpF(radiusDp)
    setColor(fillColor)
    if (strokeWidthDp > 0f && strokeColor != Color.TRANSPARENT) {
        setStroke(ctx.dpF(strokeWidthDp).toInt().coerceAtLeast(1), strokeColor)
    }
}

internal fun makeRipplePill(
    ctx: Context,
    fillColor: Int,
    rippleColor: Int,
    radiusDp: Float,
    strokeColor: Int = Color.TRANSPARENT,
    strokeWidthDp: Float = 0f,
): Drawable {
    val content = makeRoundedDrawable(ctx, fillColor, radiusDp, strokeColor, strokeWidthDp)
    val mask = makeRoundedDrawable(ctx, Color.BLACK, radiusDp)
    return RippleDrawable(ColorStateList.valueOf(rippleColor), content, mask)
}

internal object PhosphorPaths {
    const val CLOSE = "M208.49,191.51a12,12,0,0,1-17,17L128,145,64.49,208.49a12,12,0,0,1-17-17L111,128,47.51,64.49a12,12,0,0,1,17-17L128,111l63.51-63.52a12,12,0,0,1,17,17L145,128Z"
    const val SPEAK = "M155.51,24.81a8,8,0,0,0-8.42.88L77.25,80H32A16,16,0,0,0,16,96v64a16,16,0,0,0,16,16H77.25l69.84,54.31A8,8,0,0,0,160,224V32A8,8,0,0,0,155.51,24.81ZM32,96H72v64H32ZM144,207.64,88,164.09V91.91l56-43.55Zm54-106.08a40,40,0,0,1,0,52.88,8,8,0,0,1-12-10.58,24,24,0,0,0,0-31.72,8,8,0,0,1,12-10.58ZM248,128a79.9,79.9,0,0,1-20.37,53.34,8,8,0,0,1-11.92-10.67,64,64,0,0,0,0-85.33,8,8,0,1,1,11.92-10.67A79.83,79.83,0,0,1,248,128Z"
    const val COPY = "M216,32H88a8,8,0,0,0-8,8V80H40a8,8,0,0,0-8,8V216a8,8,0,0,0,8,8H168a8,8,0,0,0,8-8V176h40a8,8,0,0,0,8-8V40A8,8,0,0,0,216,32ZM160,208H48V96H160Zm48-48H176V88a8,8,0,0,0-8-8H96V48H208Z"
    const val BOOKMARK = "M184,32H72A16,16,0,0,0,56,48V224a8,8,0,0,0,12.24,6.78L128,193.43l59.77,37.35A8,8,0,0,0,200,224V48A16,16,0,0,0,184,32Zm0,177.57-51.77-32.35a8,8,0,0,0-8.48,0L72,209.57V48H184Z"
    const val BOOKMARK_FILL = "M184,32H72A16,16,0,0,0,56,48V224a8,8,0,0,0,12.24,6.78L128,193.43l59.77,37.35A8,8,0,0,0,200,224V48A16,16,0,0,0,184,32Z"
}

private val phosphorPathCache = HashMap<String, Path>()

internal fun phosphorDrawable(ctx: Context, pathData: String, color: Int, sizeDp: Int): Drawable {
    val sizePx = ctx.dpF(sizeDp.toFloat()).toInt().coerceAtLeast(1)
    val basePath = synchronized(phosphorPathCache) {
        phosphorPathCache.getOrPut(pathData) { parseSvgPathData(pathData) }
    }
    return PhosphorPathDrawable(basePath, color, sizePx)
}

private class PhosphorPathDrawable(
    private val sourcePath: Path,
    color: Int,
    private val sizePx: Int,
) : Drawable() {
    private val paint = Paint(Paint.ANTI_ALIAS_FLAG).apply {
        style = Paint.Style.FILL
        this.color = color
    }
    private val drawPath = Path()
    private val matrix = Matrix()
    private var baseAlpha = Color.alpha(color)

    override fun getIntrinsicWidth(): Int = sizePx
    override fun getIntrinsicHeight(): Int = sizePx

    override fun onBoundsChange(bounds: Rect) {
        super.onBoundsChange(bounds)
        val w = bounds.width().toFloat()
        val h = bounds.height().toFloat()
        if (w <= 0f || h <= 0f) return
        val scale = minOf(w, h) / 256f
        val dx = bounds.left + (w - 256f * scale) * 0.5f
        val dy = bounds.top + (h - 256f * scale) * 0.5f
        matrix.reset()
        matrix.setScale(scale, scale)
        matrix.postTranslate(dx, dy)
        drawPath.set(sourcePath)
        drawPath.transform(matrix)
    }

    override fun draw(canvas: Canvas) {
        if (bounds.isEmpty) return
        canvas.drawPath(drawPath, paint)
    }

    override fun setAlpha(alpha: Int) {
        paint.alpha = (baseAlpha * alpha) / 255
        invalidateSelf()
    }

    override fun setColorFilter(colorFilter: ColorFilter?) {
        paint.colorFilter = colorFilter
        invalidateSelf()
    }

    @Deprecated("Deprecated in Java")
    override fun getOpacity(): Int = PixelFormat.TRANSLUCENT
}

private fun parseSvgPathData(d: String): Path {
    val path = Path()
    var i = 0
    val n = d.length
    var cmd = 0.toChar()
    var cx = 0f
    var cy = 0f
    var sx = 0f
    var sy = 0f

    fun skipSep() {
        while (i < n && (d[i] == ' ' || d[i] == ',' || d[i] == '\t' || d[i] == '\n' || d[i] == '\r')) {
            i++
        }
    }

    fun hasNum(): Boolean {
        skipSep()
        if (i >= n) return false
        val ch = d[i]
        return ch in '0'..'9' || ch == '-' || ch == '+' || ch == '.'
    }

    fun readNum(): Float {
        skipSep()
        val start = i
        if (i < n && (d[i] == '+' || d[i] == '-')) i++
        var sawDot = false
        while (i < n) {
            val ch = d[i]
            if (ch in '0'..'9') {
                i++
            } else if (ch == '.' && !sawDot) {
                sawDot = true
                i++
            } else {
                break
            }
        }
        return d.substring(start, i).toFloat()
    }

    fun readFlag(): Boolean {
        skipSep()
        val ch = d[i++]
        return ch == '1'
    }

    while (true) {
        skipSep()
        if (i >= n) break
        val ch = d[i]
        if (ch in 'A'..'Z' || ch in 'a'..'z') {
            cmd = ch
            i++
        }
        when (cmd) {
            'M', 'm' -> {
                var first = true
                while (hasNum()) {
                    var x = readNum()
                    var y = readNum()
                    if (cmd == 'm') {
                        x += cx
                        y += cy
                    }
                    if (first) {
                        path.moveTo(x, y)
                        sx = x
                        sy = y
                        first = false
                    } else {
                        path.lineTo(x, y)
                    }
                    cx = x
                    cy = y
                }
            }
            'L', 'l' -> {
                while (hasNum()) {
                    var x = readNum()
                    var y = readNum()
                    if (cmd == 'l') {
                        x += cx
                        y += cy
                    }
                    path.lineTo(x, y)
                    cx = x
                    cy = y
                }
            }
            'H', 'h' -> {
                while (hasNum()) {
                    var x = readNum()
                    if (cmd == 'h') x += cx
                    path.lineTo(x, cy)
                    cx = x
                }
            }
            'V', 'v' -> {
                while (hasNum()) {
                    var y = readNum()
                    if (cmd == 'v') y += cy
                    path.lineTo(cx, y)
                    cy = y
                }
            }
            'A', 'a' -> {
                while (hasNum()) {
                    val rx = readNum()
                    val ry = readNum()
                    val xAxisRot = readNum()
                    val largeArc = readFlag()
                    val sweep = readFlag()
                    var x = readNum()
                    var y = readNum()
                    if (cmd == 'a') {
                        x += cx
                        y += cy
                    }
                    svgArcTo(path, cx, cy, x, y, rx, ry, xAxisRot, largeArc, sweep)
                    cx = x
                    cy = y
                }
            }
            'Z', 'z' -> {
                path.close()
                cx = sx
                cy = sy
            }
            else -> break
        }
    }
    return path
}

private fun svgArcTo(
    path: Path,
    x0: Float,
    y0: Float,
    x1: Float,
    y1: Float,
    rawRx: Float,
    rawRy: Float,
    thetaDeg: Float,
    largeArc: Boolean,
    sweep: Boolean,
) {
    val rx0 = abs(rawRx).toDouble()
    val ry0 = abs(rawRy).toDouble()
    if (rx0 == 0.0 || ry0 == 0.0 || (x0 == x1 && y0 == y1)) {
        path.lineTo(x1, y1)
        return
    }
    val theta = Math.toRadians(thetaDeg.toDouble())
    val cosT = cos(theta)
    val sinT = sin(theta)
    val dx = (x0 - x1) * 0.5
    val dy = (y0 - y1) * 0.5
    val x1p = cosT * dx + sinT * dy
    val y1p = -sinT * dx + cosT * dy

    var rx = rx0
    var ry = ry0
    val lam = (x1p * x1p) / (rx * rx) + (y1p * y1p) / (ry * ry)
    if (lam > 1.0) {
        val s = sqrt(lam)
        rx *= s
        ry *= s
    }

    val rxSq = rx * rx
    val rySq = ry * ry
    val x1pSq = x1p * x1p
    val y1pSq = y1p * y1p
    val denom = rxSq * y1pSq + rySq * x1pSq
    if (denom == 0.0) {
        path.lineTo(x1, y1)
        return
    }
    val num = (rxSq * rySq - rxSq * y1pSq - rySq * x1pSq).coerceAtLeast(0.0)
    var coef = sqrt(num / denom)
    if (largeArc == sweep) coef = -coef
    val cxp = coef * (rx * y1p / ry)
    val cyp = coef * (-ry * x1p / rx)

    val ecx = cosT * cxp - sinT * cyp + (x0 + x1) * 0.5
    val ecy = sinT * cxp + cosT * cyp + (y0 + y1) * 0.5

    fun angle(ux: Double, uy: Double, vx: Double, vy: Double): Double {
        val dot = ux * vx + uy * vy
        val mag = sqrt((ux * ux + uy * uy) * (vx * vx + vy * vy))
        if (mag == 0.0) return 0.0
        val a = acos((dot / mag).coerceIn(-1.0, 1.0))
        return if (ux * vy - uy * vx < 0.0) -a else a
    }

    val ux = (x1p - cxp) / rx
    val uy = (y1p - cyp) / ry
    val vx = (-x1p - cxp) / rx
    val vy = (-y1p - cyp) / ry
    val startA = angle(1.0, 0.0, ux, uy)
    var deltaA = angle(ux, uy, vx, vy)
    if (!sweep && deltaA > 0.0) deltaA -= 2.0 * Math.PI
    if (sweep && deltaA < 0.0) deltaA += 2.0 * Math.PI

    // Approximate arc with cubic Bezier segments (handles arbitrary rotation cleanly without Matrix gymnastics).
    val segs = ceil(abs(deltaA) / (Math.PI * 0.5)).toInt().coerceAtLeast(1)
    val step = deltaA / segs
    for (s in 0 until segs) {
        val a1 = startA + s * step
        val a2 = a1 + step
        val alpha = sin(step) * (sqrt(4.0 + 3.0 * kotlin.math.tan(step * 0.5) * kotlin.math.tan(step * 0.5)) - 1.0) / 3.0
        val cos1 = cos(a1)
        val sin1 = sin(a1)
        val cos2 = cos(a2)
        val sin2 = sin(a2)
        fun ptX(c: Double, sn: Double) = ecx + cosT * rx * c - sinT * ry * sn
        fun ptY(c: Double, sn: Double) = ecy + sinT * rx * c + cosT * ry * sn
        val sx1 = ptX(cos1, sin1)
        val sy1 = ptY(cos1, sin1)
        val ex = ptX(cos2, sin2)
        val ey = ptY(cos2, sin2)
        val c1x = sx1 + alpha * (-cosT * rx * sin1 - sinT * ry * cos1)
        val c1y = sy1 + alpha * (-sinT * rx * sin1 + cosT * ry * cos1)
        val c2x = ex - alpha * (-cosT * rx * sin2 - sinT * ry * cos2)
        val c2y = ey - alpha * (-sinT * rx * sin2 + cosT * ry * cos2)
        path.cubicTo(c1x.toFloat(), c1y.toFloat(), c2x.toFloat(), c2y.toFloat(), ex.toFloat(), ey.toFloat())
    }
}
