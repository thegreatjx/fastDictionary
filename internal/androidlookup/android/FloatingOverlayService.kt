package dev.mygo

import android.animation.Animator
import android.animation.AnimatorListenerAdapter
import android.animation.ValueAnimator
import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.app.Service
import android.content.ClipboardManager
import android.content.Context
import android.content.Intent
import android.content.pm.ServiceInfo
import android.content.res.Configuration
import android.graphics.PixelFormat
import android.os.Build
import android.os.Handler
import android.os.IBinder
import android.os.Looper
import android.provider.Settings
import android.view.Gravity
import android.view.HapticFeedbackConstants
import android.view.MotionEvent
import android.view.View
import android.view.ViewConfiguration
import android.view.WindowManager
import android.view.animation.DecelerateInterpolator
import android.view.animation.OvershootInterpolator
import android.widget.ImageView
import kotlin.math.hypot
import kotlin.math.roundToInt

/**
 * Persistent edge-snapping floating translation bubble with:
 * - Smooth edge snap + idle semi-transparent edge tuck (zero distraction)
 * - Drag-to-bottom magnetic 'X' dismiss target with haptic feedback
 * - Tap to open focusable native OverlayCardView and instantly read & translate clipboard (Android 10–16 safe)
 */
class FloatingOverlayService : Service() {
    companion object {
        const val ACTION_START = "dev.mygo.fastdict.OVERLAY_START"
        const val ACTION_STOP = "dev.mygo.fastdict.OVERLAY_STOP"
        const val ACTION_OPEN_CARD = "dev.mygo.fastdict.OVERLAY_OPEN_CARD"

        private const val CHANNEL_ID = "fastdict_floating_overlay"
        private const val NOTIF_ID = 4102
        private const val IDLE_DIM_DELAY_MS = 3200L
    }

    private val mainHandler = Handler(Looper.getMainLooper())
    private lateinit var wm: WindowManager
    private var touchSlop: Int = 16

    private var ballSizePx: Int = 0
    private var edgeMarginPx: Int = 0
    private var edgeTuckPx: Int = 0
    private var dismissSizePx: Int = 0
    private var dismissBottomMarginPx: Int = 0
    private var dismissCaptureRadiusPx: Float = 0f

    private var ballView: ImageView? = null
    private var ballDrawable: FloatingBallDrawable? = null
    private var ballParams: WindowManager.LayoutParams? = null
    private var edgeRight: Boolean = true
    private var yFraction: Float = 0.42f
    private var tucked: Boolean = false

    private var dismissView: ImageView? = null
    private var dismissDrawable: DismissTargetDrawable? = null
    private var dismissShown: Boolean = false
    private var dismissCaptured: Boolean = false

    private var cardView: OverlayCardView? = null
    private var snapAnim: ValueAnimator? = null

    private val idleDimRunnable = Runnable { applyIdleTuck() }

    private val configListener: (OverlayRuntimeConfig) -> Unit = { cfg ->
        val next = OverlayThemes.resolve(cfg.theme)
        ballDrawable?.updatePalette(next)
    }

    override fun onBind(intent: Intent?): IBinder? = null

    override fun onCreate() {
        super.onCreate()
        wm = getSystemService(Context.WINDOW_SERVICE) as WindowManager
        touchSlop = ViewConfiguration.get(this).scaledTouchSlop

        ballSizePx = dp(46)
        edgeMarginPx = dp(8)
        edgeTuckPx = dp(11)
        dismissSizePx = dp(60)
        dismissBottomMarginPx = dp(44)
        dismissCaptureRadiusPx = dpF(74f)

        edgeRight = OverlayPrefs.loadEdgeRight(this)
        yFraction = OverlayPrefs.loadYFraction(this)

        // Warm Go headless runtime early so offline ECDICT & translation engine are instant on first tap.
        OverlayBridge.ensureGoStarted(this)
        OverlayBridge.addConfigListener(configListener)
    }

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        when (intent?.action) {
            ACTION_STOP -> {
                stopSelf()
                return START_NOT_STICKY
            }
            ACTION_OPEN_CARD -> {
                if (!Settings.canDrawOverlays(this)) {
                    stopSelf()
                    return START_NOT_STICKY
                }
                startForegroundSafe()
                ensureBallAttached()
                OverlayBridge.onServiceStateChanged(this, true)
                openTranslationCard()
                return START_STICKY
            }
        }

        if (!Settings.canDrawOverlays(this)) {
            stopSelf()
            return START_NOT_STICKY
        }

        startForegroundSafe()
        ensureBallAttached()
        OverlayBridge.onServiceStateChanged(this, true)
        return START_STICKY
    }

    override fun onConfigurationChanged(newConfig: Configuration) {
        super.onConfigurationChanged(newConfig)
        repositionBallToEdge(animated = false)
    }

    override fun onDestroy() {
        mainHandler.removeCallbacks(idleDimRunnable)
        snapAnim?.cancel()
        OverlayBridge.removeConfigListener(configListener)
        removeCardView()
        removeDismissView()
        removeBallView()
        OverlayBridge.onServiceStateChanged(this, false)
        super.onDestroy()
    }

    private fun startForegroundSafe() {
        val nm = getSystemService(Context.NOTIFICATION_SERVICE) as NotificationManager
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
            val ch = NotificationChannel(
                CHANNEL_ID,
                "悬浮翻译球",
                NotificationManager.IMPORTANCE_MIN,
            ).apply {
                description = "保持屏幕边缘悬浮翻译球随时可用"
                setShowBadge(false)
                enableLights(false)
                enableVibration(false)
            }
            nm.createNotificationChannel(ch)
        }

        val openPending = PendingIntent.getService(
            this,
            1,
            Intent(this, FloatingOverlayService::class.java).apply { action = ACTION_OPEN_CARD },
            PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE,
        )
        val stopPending = PendingIntent.getService(
            this,
            2,
            Intent(this, FloatingOverlayService::class.java).apply { action = ACTION_STOP },
            PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE,
        )

        val builder = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
            Notification.Builder(this, CHANNEL_ID)
        } else {
            @Suppress("DEPRECATION")
            Notification.Builder(this)
        }

        val iconRes = applicationInfo.icon.takeIf { it != 0 } ?: android.R.drawable.ic_menu_search
        val notification = builder
            .setSmallIcon(iconRes)
            .setContentTitle("fast词典 悬浮翻译球已开启")
            .setContentText("复制文字后轻点悬浮球即翻 · 拖到底部 ✕ 关闭")
            .setOngoing(true)
            .setContentIntent(openPending)
            .addAction(Notification.Action.Builder(null, "翻译剪贴板", openPending).build())
            .addAction(Notification.Action.Builder(null, "关闭", stopPending).build())
            .build()

        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.UPSIDE_DOWN_CAKE) {
            startForeground(NOTIF_ID, notification, ServiceInfo.FOREGROUND_SERVICE_TYPE_SPECIAL_USE)
        } else {
            startForeground(NOTIF_ID, notification)
        }
    }

    private fun screenBounds(): Pair<Int, Int> {
        return if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.R) {
            val b = wm.currentWindowMetrics.bounds
            b.width() to b.height()
        } else {
            val dm = resources.displayMetrics
            dm.widthPixels to dm.heightPixels
        }
    }

    private fun safeVerticalRange(screenH: Int): Pair<Int, Int> {
        val minY = dp(44)
        val maxY = (screenH - ballSizePx - dp(72)).coerceAtLeast(minY)
        return minY to maxY
    }

    private fun overlayWindowType(): Int =
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
            WindowManager.LayoutParams.TYPE_APPLICATION_OVERLAY
        } else {
            @Suppress("DEPRECATION")
            WindowManager.LayoutParams.TYPE_PHONE
        }

    private fun ensureBallAttached() {
        if (ballView != null) {
            ballView?.visibility = if (cardView == null) View.VISIBLE else View.INVISIBLE
            return
        }

        val palette = OverlayThemes.resolve(OverlayBridge.loadPersistedConfig(this).theme)
        val drawable = FloatingBallDrawable(this, palette)
        ballDrawable = drawable

        val (screenW, screenH) = screenBounds()
        val (minY, maxY) = safeVerticalRange(screenH)
        val initY = (minY + (maxY - minY) * yFraction).roundToInt().coerceIn(minY, maxY)
        val initX = if (edgeRight) screenW - ballSizePx - edgeMarginPx else edgeMarginPx

        val params = WindowManager.LayoutParams(
            ballSizePx,
            ballSizePx,
            overlayWindowType(),
            WindowManager.LayoutParams.FLAG_NOT_FOCUSABLE or
                WindowManager.LayoutParams.FLAG_NOT_TOUCH_MODAL or
                WindowManager.LayoutParams.FLAG_LAYOUT_NO_LIMITS,
            PixelFormat.TRANSLUCENT,
        ).apply {
            gravity = Gravity.TOP or Gravity.START
            x = initX
            y = initY
        }

        val view = ImageView(this).apply {
            setImageDrawable(drawable)
            elevation = dpF(8f)
            contentDescription = "fast词典 悬浮翻译球"
            scaleX = 0.7f
            scaleY = 0.7f
            alpha = 0f
            setOnTouchListener(BallTouchListener())
        }

        ballParams = params
        ballView = view
        runCatching { wm.addView(view, params) }

        view.animate()
            .alpha(1f)
            .scaleX(1f)
            .scaleY(1f)
            .setDuration(220L)
            .setInterpolator(OvershootInterpolator(1.2f))
            .start()

        scheduleIdleDim()
    }

    private fun removeBallView() {
        val v = ballView ?: return
        ballView = null
        ballParams = null
        runCatching { wm.removeViewImmediate(v) }
    }

    private fun scheduleIdleDim() {
        mainHandler.removeCallbacks(idleDimRunnable)
        mainHandler.postDelayed(idleDimRunnable, IDLE_DIM_DELAY_MS)
    }

    private fun wakeBall() {
        mainHandler.removeCallbacks(idleDimRunnable)
        val v = ballView ?: return
        v.animate().cancel()
        v.alpha = 1f
        if (tucked) {
            tucked = false
            val p = ballParams ?: return
            val (screenW, _) = screenBounds()
            p.x = if (edgeRight) screenW - ballSizePx - edgeMarginPx else edgeMarginPx
            updateBallLayoutSafe(v, p)
        }
    }

    private fun applyIdleTuck() {
        if (cardView != null || dismissShown) return
        val v = ballView ?: return
        val p = ballParams ?: return
        val (screenW, _) = screenBounds()
        tucked = true
        val startX = p.x
        val targetX = if (edgeRight) screenW - ballSizePx + edgeTuckPx else -edgeTuckPx

        v.animate().alpha(0.48f).setDuration(260L).start()
        snapAnim?.cancel()
        snapAnim = ValueAnimator.ofInt(startX, targetX).apply {
            duration = 260L
            interpolator = DecelerateInterpolator()
            addUpdateListener { anim ->
                val curView = ballView ?: return@addUpdateListener
                val curParams = ballParams ?: return@addUpdateListener
                curParams.x = anim.animatedValue as Int
                updateBallLayoutSafe(curView, curParams)
            }
            start()
        }
    }

    private fun repositionBallToEdge(animated: Boolean) {
        val v = ballView ?: return
        val p = ballParams ?: return
        val (screenW, screenH) = screenBounds()
        val (minY, maxY) = safeVerticalRange(screenH)
        val clampedY = p.y.coerceIn(minY, maxY)
        edgeRight = (p.x + ballSizePx / 2) >= screenW / 2
        yFraction = if (maxY > minY) (clampedY - minY).toFloat() / (maxY - minY).toFloat() else 0.42f
        OverlayPrefs.saveBallPosition(this, edgeRight, yFraction)

        val targetX = if (edgeRight) screenW - ballSizePx - edgeMarginPx else edgeMarginPx
        tucked = false

        if (!animated) {
            p.x = targetX
            p.y = clampedY
            updateBallLayoutSafe(v, p)
            scheduleIdleDim()
            return
        }

        val startX = p.x
        val startY = p.y
        snapAnim?.cancel()
        snapAnim = ValueAnimator.ofFloat(0f, 1f).apply {
            duration = 240L
            interpolator = OvershootInterpolator(0.75f)
            addUpdateListener { anim ->
                val f = anim.animatedValue as Float
                val curView = ballView ?: return@addUpdateListener
                val curParams = ballParams ?: return@addUpdateListener
                curParams.x = (startX + (targetX - startX) * f).roundToInt()
                curParams.y = (startY + (clampedY - startY) * f).roundToInt()
                updateBallLayoutSafe(curView, curParams)
            }
            addListener(object : AnimatorListenerAdapter() {
                override fun onAnimationEnd(animation: Animator) {
                    scheduleIdleDim()
                }
            })
            start()
        }
    }

    private fun updateBallLayoutSafe(v: View, p: WindowManager.LayoutParams) {
        if (v.isAttachedToWindow) {
            runCatching { wm.updateViewLayout(v, p) }
        }
    }

    // --- Bottom magnetic dismiss target ('X') ---

    private fun showDismissTarget() {
        if (dismissShown) return
        dismissShown = true
        dismissCaptured = false

        val drawable = DismissTargetDrawable(this)
        dismissDrawable = drawable

        val view = ImageView(this).apply {
            setImageDrawable(drawable)
            alpha = 0f
            scaleX = 0.75f
            scaleY = 0.75f
            translationY = dpF(28f)
        }

        val params = WindowManager.LayoutParams(
            dismissSizePx,
            dismissSizePx,
            overlayWindowType(),
            WindowManager.LayoutParams.FLAG_NOT_FOCUSABLE or
                WindowManager.LayoutParams.FLAG_NOT_TOUCHABLE or
                WindowManager.LayoutParams.FLAG_LAYOUT_IN_SCREEN,
            PixelFormat.TRANSLUCENT,
        ).apply {
            gravity = Gravity.BOTTOM or Gravity.CENTER_HORIZONTAL
            y = dismissBottomMarginPx
        }

        dismissView = view
        runCatching { wm.addView(view, params) }
        view.animate()
            .alpha(1f)
            .scaleX(1f)
            .scaleY(1f)
            .translationY(0f)
            .setDuration(180L)
            .setInterpolator(DecelerateInterpolator(1.4f))
            .start()
    }

    private fun hideDismissTarget() {
        if (!dismissShown) return
        dismissShown = false
        val v = dismissView ?: return
        v.animate()
            .alpha(0f)
            .scaleX(0.75f)
            .scaleY(0.75f)
            .translationY(dpF(24f))
            .setDuration(140L)
            .setListener(object : AnimatorListenerAdapter() {
                override fun onAnimationEnd(animation: Animator) {
                    removeDismissView()
                }
            })
            .start()
    }

    private fun removeDismissView() {
        dismissShown = false
        val v = dismissView ?: return
        dismissView = null
        dismissDrawable = null
        runCatching { wm.removeViewImmediate(v) }
    }

    private fun updateDismissMagnet(rawBallX: Int, rawBallY: Int): Pair<Int, Int> {
        val (screenW, screenH) = screenBounds()
        val targetCenterX = screenW / 2f
        val targetCenterY = (screenH - dismissBottomMarginPx - dismissSizePx / 2).toFloat()

        val ballCenterX = rawBallX + ballSizePx / 2f
        val ballCenterY = rawBallY + ballSizePx / 2f
        val dist = hypot((ballCenterX - targetCenterX).toDouble(), (ballCenterY - targetCenterY).toDouble()).toFloat()

        val inside = dist <= dismissCaptureRadiusPx
        if (inside != dismissCaptured) {
            dismissCaptured = inside
            dismissDrawable?.captured = inside
            dismissView?.animate()
                ?.scaleX(if (inside) 1.18f else 1f)
                ?.scaleY(if (inside) 1.18f else 1f)
                ?.setDuration(140L)
                ?.start()
            if (inside) {
                ballView?.performHapticFeedback(HapticFeedbackConstants.CLOCK_TICK)
            }
        }

        if (inside) {
            val snappedX = (targetCenterX - ballSizePx / 2f)
            val snappedY = (targetCenterY - ballSizePx / 2f)
            val pullX = (rawBallX + (snappedX - rawBallX) * 0.58f).roundToInt()
            val pullY = (rawBallY + (snappedY - rawBallY) * 0.58f).roundToInt()
            return pullX to pullY
        }
        return rawBallX to rawBallY
    }

    // --- Focusable Overlay Card (Android 10–16 clipboard read + instant display) ---

    private fun openTranslationCard() {
        if (cardView != null) return
        mainHandler.removeCallbacks(idleDimRunnable)
        ballView?.visibility = View.INVISIBLE

        val card = OverlayCardView(
            context = this,
            showPasteAction = true,
            onRequestReadClipboard = { readClipboardText() },
            onDismiss = {
                removeCardView()
                ballView?.let { v ->
                    v.visibility = View.VISIBLE
                    v.alpha = 1f
                    tucked = false
                    repositionBallToEdge(animated = false)
                }
            },
        )

        val params = WindowManager.LayoutParams(
            WindowManager.LayoutParams.MATCH_PARENT,
            WindowManager.LayoutParams.MATCH_PARENT,
            overlayWindowType(),
            WindowManager.LayoutParams.FLAG_LAYOUT_IN_SCREEN,
            PixelFormat.TRANSLUCENT,
        ).apply {
            gravity = Gravity.CENTER
            softInputMode = WindowManager.LayoutParams.SOFT_INPUT_ADJUST_RESIZE
        }

        cardView = card
        runCatching { wm.addView(card, params) }

        // Android 10+ grants clipboard read the moment our overlay window acquires focus.
        card.runOnceFocused {
            val clip = readClipboardText()
            if (!clip.isNullOrBlank()) {
                card.startLookup(clip, forceOnline = false, rememberClip = true)
            } else {
                card.showEmptyClipboardState()
            }
        }
    }

    private fun removeCardView() {
        val c = cardView ?: return
        cardView = null
        runCatching { wm.removeViewImmediate(c) }
    }

    private fun readClipboardText(): String? {
        val cm = getSystemService(Context.CLIPBOARD_SERVICE) as? ClipboardManager ?: return null
        val clip = cm.primaryClip ?: return null
        if (clip.itemCount <= 0) return null
        return clip.getItemAt(0).coerceToText(this)?.toString()?.trim()?.takeIf { it.isNotEmpty() }
    }

    private inner class BallTouchListener : View.OnTouchListener {
        private var downRawX = 0f
        private var downRawY = 0f
        private var startX = 0
        private var startY = 0
        private var dragging = false
        private var downTime = 0L

        override fun onTouch(v: View, event: MotionEvent): Boolean {
            val p = ballParams ?: return false
            when (event.actionMasked) {
                MotionEvent.ACTION_DOWN -> {
                    snapAnim?.cancel()
                    wakeBall()
                    downRawX = event.rawX
                    downRawY = event.rawY
                    startX = p.x
                    startY = p.y
                    dragging = false
                    downTime = System.currentTimeMillis()
                    v.animate().scaleX(0.92f).scaleY(0.92f).setDuration(80L).start()
                    return true
                }
                MotionEvent.ACTION_MOVE -> {
                    val dx = event.rawX - downRawX
                    val dy = event.rawY - downRawY
                    if (!dragging && hypot(dx.toDouble(), dy.toDouble()) > touchSlop) {
                        dragging = true
                        v.animate().scaleX(1.04f).scaleY(1.04f).setDuration(90L).start()
                        showDismissTarget()
                    }
                    if (dragging) {
                        val rawX = (startX + dx).roundToInt()
                        val rawY = (startY + dy).roundToInt()
                        val (fx, fy) = updateDismissMagnet(rawX, rawY)
                        p.x = fx
                        p.y = fy
                        updateBallLayoutSafe(v, p)
                    }
                    return true
                }
                MotionEvent.ACTION_UP, MotionEvent.ACTION_CANCEL -> {
                    v.animate().scaleX(1f).scaleY(1f).setDuration(100L).start()
                    if (dragging) {
                        if (dismissCaptured) {
                            v.performHapticFeedback(HapticFeedbackConstants.LONG_PRESS)
                            v.animate()
                                .alpha(0f)
                                .scaleX(0.3f)
                                .scaleY(0.3f)
                                .setDuration(120L)
                                .setListener(object : AnimatorListenerAdapter() {
                                    override fun onAnimationEnd(animation: Animator) {
                                        stopSelf()
                                    }
                                })
                                .start()
                            hideDismissTarget()
                        } else {
                            hideDismissTarget()
                            repositionBallToEdge(animated = true)
                        }
                    } else if (event.actionMasked == MotionEvent.ACTION_UP &&
                        System.currentTimeMillis() - downTime < 450L
                    ) {
                        v.performHapticFeedback(HapticFeedbackConstants.KEYBOARD_TAP)
                        openTranslationCard()
                    } else {
                        scheduleIdleDim()
                    }
                    return true
                }
            }
            return false
        }
    }
}
