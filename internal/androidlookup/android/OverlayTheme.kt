package dev.mygo

import android.content.Context
import android.content.res.ColorStateList
import android.graphics.Canvas
import android.graphics.Color
import android.graphics.ColorFilter
import android.graphics.Paint
import android.graphics.PixelFormat
import android.graphics.Typeface
import android.graphics.drawable.Drawable
import android.graphics.drawable.GradientDrawable
import android.graphics.drawable.RippleDrawable
import android.util.TypedValue

internal data class OverlayPalette(
    val id: String,
    val dark: Boolean,
    val surface: Int,
    val surfaceSubtle: Int,
    val surfacePress: Int,
    val text: Int,
    val textSec: Int,
    val textMuted: Int,
    val hairline: Int,
    val borderSubtle: Int,
    val accent: Int,
    val accentSoft: Int,
    val accentText: Int,
    val danger: Int,
    val dangerSoft: Int,
    val scrim: Int,
    val ballHalo: Int,
)

internal object OverlayThemes {
    private val classic = OverlayPalette(
        id = "classic",
        dark = false,
        surface = Color.parseColor("#FFFFFF"),
        surfaceSubtle = Color.parseColor("#F1F4F9"),
        surfacePress = Color.parseColor("#E2E8F0"),
        text = Color.parseColor("#0F1419"),
        textSec = Color.parseColor("#3E4C5E"),
        textMuted = Color.parseColor("#56657A"),
        hairline = Color.parseColor("#E6EAF0"),
        borderSubtle = Color.parseColor("#DCE3EC"),
        accent = Color.parseColor("#1E4ED8"),
        accentSoft = Color.parseColor("#EBF0FD"),
        accentText = Color.parseColor("#FFFFFF"),
        danger = Color.parseColor("#C23B3B"),
        dangerSoft = Color.parseColor("#FDECEC"),
        scrim = Color.argb(72, 15, 20, 25),
        ballHalo = Color.argb(225, 255, 255, 255),
    )

    // Warm paper palette: strictly avoids pure #FFFFFF anywhere.
    private val paper = OverlayPalette(
        id = "paper",
        dark = false,
        surface = Color.parseColor("#FCFBF8"),
        surfaceSubtle = Color.parseColor("#F0ECE2"),
        surfacePress = Color.parseColor("#E2DBC9"),
        text = Color.parseColor("#1F1C18"),
        textSec = Color.parseColor("#4A443C"),
        textMuted = Color.parseColor("#5E574E"),
        hairline = Color.parseColor("#E5DFD3"),
        borderSubtle = Color.parseColor("#D9D1C1"),
        accent = Color.parseColor("#256155"),
        accentSoft = Color.parseColor("#E6F0ED"),
        accentText = Color.parseColor("#FCFBF8"),
        danger = Color.parseColor("#C23B3B"),
        dangerSoft = Color.parseColor("#F6E4E1"),
        scrim = Color.argb(76, 31, 28, 24),
        ballHalo = Color.argb(230, 252, 251, 248),
    )

    private val dark = OverlayPalette(
        id = "dark",
        dark = true,
        surface = Color.parseColor("#161B22"),
        surfaceSubtle = Color.parseColor("#21262D"),
        surfacePress = Color.parseColor("#30363D"),
        text = Color.parseColor("#E6EDF3"),
        textSec = Color.parseColor("#9BA7B4"),
        textMuted = Color.parseColor("#8B949E"),
        hairline = Color.parseColor("#262C36"),
        borderSubtle = Color.parseColor("#30363D"),
        accent = Color.parseColor("#58A6FF"),
        accentSoft = Color.parseColor("#1A2B45"),
        accentText = Color.parseColor("#0D1117"),
        danger = Color.parseColor("#F85149"),
        dangerSoft = Color.parseColor("#3A1D21"),
        scrim = Color.argb(136, 0, 0, 0),
        ballHalo = Color.argb(190, 22, 27, 34),
    )

    fun resolve(themeId: String?): OverlayPalette = when (themeId?.lowercase()?.trim()) {
        "paper" -> paper
        "dark" -> dark
        else -> classic
    }
}

internal object OverlayPrefs {
    private const val PREF_NAME = "fastdict_overlay"
    private const val KEY_THEME = "theme"
    private const val KEY_TARGET_LABEL = "target_label"
    private const val KEY_PREFER_US = "prefer_us"
    private const val KEY_EDGE_RIGHT = "ball_edge_right"
    private const val KEY_Y_FRACTION = "ball_y_fraction"

    private fun prefs(ctx: Context) =
        ctx.applicationContext.getSharedPreferences(PREF_NAME, Context.MODE_PRIVATE)

    fun loadTheme(ctx: Context): String = prefs(ctx).getString(KEY_THEME, "classic") ?: "classic"
    fun loadTargetLabel(ctx: Context): String = prefs(ctx).getString(KEY_TARGET_LABEL, "简体中文") ?: "简体中文"
    fun loadPreferUS(ctx: Context): Boolean = prefs(ctx).getBoolean(KEY_PREFER_US, true)
    fun loadEdgeRight(ctx: Context): Boolean = prefs(ctx).getBoolean(KEY_EDGE_RIGHT, true)
    fun loadYFraction(ctx: Context): Float = prefs(ctx).getFloat(KEY_Y_FRACTION, 0.42f).coerceIn(0.12f, 0.80f)

    fun saveConfig(ctx: Context, theme: String, targetLabel: String, preferUS: Boolean) {
        prefs(ctx).edit()
            .putString(KEY_THEME, theme)
            .putString(KEY_TARGET_LABEL, targetLabel)
            .putBoolean(KEY_PREFER_US, preferUS)
            .apply()
    }

    fun saveBallPosition(ctx: Context, edgeRight: Boolean, yFraction: Float) {
        prefs(ctx).edit()
            .putBoolean(KEY_EDGE_RIGHT, edgeRight)
            .putFloat(KEY_Y_FRACTION, yFraction.coerceIn(0.12f, 0.80f))
            .apply()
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
    val mask = makeRoundedDrawable(ctx, Color.WHITE, radiusDp)
    return RippleDrawable(ColorStateList.valueOf(rippleColor), content, mask)
}

/**
 * Crisp, HiDPI programmatic badge for the edge-snapping floating ball.
 * Avoids bitmap scaling or external resource files while maintaining strong
 * legibility over both light and dark apps.
 */
internal class FloatingBallDrawable(
    private val ctx: Context,
    private var palette: OverlayPalette,
) : Drawable() {
    private val fillPaint = Paint(Paint.ANTI_ALIAS_FLAG).apply { style = Paint.Style.FILL }
    private val haloPaint = Paint(Paint.ANTI_ALIAS_FLAG).apply { style = Paint.Style.STROKE }
    private val textPaint = Paint(Paint.ANTI_ALIAS_FLAG).apply {
        textAlign = Paint.Align.CENTER
        typeface = Typeface.create(Typeface.SANS_SERIF, Typeface.BOLD)
    }

    fun updatePalette(newPalette: OverlayPalette) {
        palette = newPalette
        invalidateSelf()
    }

    override fun draw(canvas: Canvas) {
        val b = bounds
        val cx = b.exactCenterX()
        val cy = b.exactCenterY()
        val strokeW = ctx.dpF(1.8f)
        val radius = (minOf(b.width(), b.height()) / 2f) - strokeW

        fillPaint.color = palette.accent
        canvas.drawCircle(cx, cy, radius, fillPaint)

        haloPaint.color = palette.ballHalo
        haloPaint.strokeWidth = strokeW
        canvas.drawCircle(cx, cy, radius, haloPaint)

        textPaint.color = palette.accentText
        textPaint.textSize = radius * 0.92f
        val fm = textPaint.fontMetrics
        val baseline = cy - (fm.ascent + fm.descent) / 2f
        canvas.drawText("译", cx, baseline, textPaint)
    }

    override fun setAlpha(alpha: Int) {
        fillPaint.alpha = alpha
        haloPaint.alpha = alpha
        textPaint.alpha = alpha
        invalidateSelf()
    }

    override fun setColorFilter(colorFilter: ColorFilter?) {
        fillPaint.colorFilter = colorFilter
        textPaint.colorFilter = colorFilter
        invalidateSelf()
    }

    @Deprecated("Deprecated in Java")
    override fun getOpacity(): Int = PixelFormat.TRANSLUCENT
}

/**
 * Circular bottom dismiss target with anti-aliased 'X' icon that turns crimson when
 * the floating ball enters its magnetic capture zone.
 */
internal class DismissTargetDrawable(
    private val ctx: Context,
) : Drawable() {
    var captured: Boolean = false
        set(value) {
            if (field != value) {
                field = value
                invalidateSelf()
            }
        }

    private val bgPaint = Paint(Paint.ANTI_ALIAS_FLAG).apply { style = Paint.Style.FILL }
    private val ringPaint = Paint(Paint.ANTI_ALIAS_FLAG).apply {
        style = Paint.Style.STROKE
        strokeWidth = ctx.dpF(1.5f)
    }
    private val crossPaint = Paint(Paint.ANTI_ALIAS_FLAG).apply {
        style = Paint.Style.STROKE
        strokeCap = Paint.Cap.ROUND
        strokeWidth = ctx.dpF(2.2f)
        color = Color.WHITE
    }

    override fun draw(canvas: Canvas) {
        val b = bounds
        val cx = b.exactCenterX()
        val cy = b.exactCenterY()
        val radius = (minOf(b.width(), b.height()) / 2f) - ctx.dpF(2f)

        bgPaint.color = if (captured) Color.parseColor("#DC2626") else Color.argb(214, 24, 29, 38)
        ringPaint.color = if (captured) Color.argb(220, 255, 255, 255) else Color.argb(90, 255, 255, 255)
        canvas.drawCircle(cx, cy, radius, bgPaint)
        canvas.drawCircle(cx, cy, radius, ringPaint)

        val arm = radius * 0.34f
        canvas.drawLine(cx - arm, cy - arm, cx + arm, cy + arm, crossPaint)
        canvas.drawLine(cx + arm, cy - arm, cx - arm, cy + arm, crossPaint)
    }

    override fun setAlpha(alpha: Int) {
        bgPaint.alpha = alpha
        ringPaint.alpha = alpha
        crossPaint.alpha = alpha
        invalidateSelf()
    }

    override fun setColorFilter(colorFilter: ColorFilter?) {
        bgPaint.colorFilter = colorFilter
        crossPaint.colorFilter = colorFilter
        invalidateSelf()
    }

    @Deprecated("Deprecated in Java")
    override fun getOpacity(): Int = PixelFormat.TRANSLUCENT
}
