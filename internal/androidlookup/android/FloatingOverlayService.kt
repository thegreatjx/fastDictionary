package dev.mygo

import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.app.Service
import android.content.ClipboardManager
import android.content.Context
import android.content.Intent
import android.content.pm.ServiceInfo
import android.graphics.PixelFormat
import android.os.Build
import android.os.Handler
import android.os.IBinder
import android.os.Looper
import android.provider.Settings
import android.util.Log
import android.view.Gravity
import android.view.WindowManager
import android.widget.Toast

class FloatingOverlayService : Service() {
    companion object {
        private const val TAG = "FastDictOverlaySvc"
        const val ACTION_OPEN_CARD = "dev.mygo.fastdict.OVERLAY_OPEN_CARD"
        const val ACTION_STOP = "dev.mygo.fastdict.OVERLAY_STOP"
        const val EXTRA_NO_BALL = "dev.mygo.fastdict.EXTRA_NO_BALL"

        private const val CHANNEL_ID = "fastdict_floating_overlay"
        private const val NOTIF_ID = 4102
    }

    private val mainHandler = Handler(Looper.getMainLooper())
    private lateinit var wm: WindowManager
    private var cardView: OverlayCardView? = null

    override fun onBind(intent: Intent?): IBinder? = null

    override fun onCreate() {
        super.onCreate()
        wm = getSystemService(Context.WINDOW_SERVICE) as WindowManager
        try {
            OverlayBridge.ensureGoStarted(this)
        } catch (e: Exception) {
            Log.e(TAG, "ensureGoStarted failed", e)
        }
    }

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        when (intent?.action) {
            ACTION_STOP -> {
                stopSelf()
                return START_NOT_STICKY
            }
            ACTION_OPEN_CARD -> {
                if (!Settings.canDrawOverlays(this)) {
                    Log.e(TAG, "ACTION_OPEN_CARD rejected: SYSTEM_ALERT_WINDOW not granted")
                    Toast.makeText(this, "悬浮窗权限未开启，无法弹出翻译卡片", Toast.LENGTH_LONG).show()
                    stopSelf()
                    return START_NOT_STICKY
                }
                // Persistent floating ball has been removed: always run in single-shot no-ball mode.
                if (!startForegroundSafe()) {
                    stopSelf()
                    return START_NOT_STICKY
                }
                notifyServiceStateChanged(false)
                openTranslationCard()
                return START_NOT_STICKY
            }
            else -> {
                // Legacy plain start or sticky restart must never resurrect a persistent ball.
                notifyServiceStateChanged(false)
                stopSelf()
                return START_NOT_STICKY
            }
        }
    }

    private fun notifyServiceStateChanged(running: Boolean) {
        try {
            OverlayBridge.onServiceStateChanged(this, running)
        } catch (e: Exception) {
            Log.e(TAG, "onServiceStateChanged($running) failed", e)
        }
    }

    override fun onDestroy() {
        mainHandler.removeCallbacksAndMessages(null)
        OverlayBridge.unregisterActiveCard(this)
        removeCardView()
        notifyServiceStateChanged(false)
        try {
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.N) {
                stopForeground(STOP_FOREGROUND_REMOVE)
            } else {
                @Suppress("DEPRECATION")
                stopForeground(true)
            }
        } catch (e: Exception) {
            Log.w(TAG, "stopForeground failed", e)
        }
        super.onDestroy()
    }

    private fun startForegroundSafe(): Boolean {
        val nm = getSystemService(Context.NOTIFICATION_SERVICE) as NotificationManager
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
            val ch = NotificationChannel(
                CHANNEL_ID,
                "悬浮翻译",
                NotificationManager.IMPORTANCE_LOW,
            ).apply {
                description = "用于显示单次跨应用翻译卡片"
                setShowBadge(false)
                enableLights(false)
                enableVibration(false)
            }
            nm.createNotificationChannel(ch)
        }

        val openPending = PendingIntent.getService(
            this,
            1,
            Intent(this, FloatingOverlayService::class.java).apply {
                action = ACTION_OPEN_CARD
                putExtra(EXTRA_NO_BALL, true)
            },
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
            .setContentTitle("fast词典 正在翻译剪贴板")
            .setContentText("点击卡片外区域即可关闭")
            .setPriority(Notification.PRIORITY_LOW)
            .setOngoing(true)
            .setContentIntent(openPending)
            .addAction(Notification.Action.Builder(null, "翻译剪贴板", openPending).build())
            .addAction(Notification.Action.Builder(null, "关闭", stopPending).build())
            .build()

        return try {
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.UPSIDE_DOWN_CAKE) {
                try {
                    startForeground(NOTIF_ID, notification, ServiceInfo.FOREGROUND_SERVICE_TYPE_SPECIAL_USE)
                } catch (e: Exception) {
                    Log.w(TAG, "typed startForeground failed, falling back to manifest type", e)
                    startForeground(NOTIF_ID, notification)
                }
            } else {
                startForeground(NOTIF_ID, notification)
            }
            true
        } catch (fallbackErr: Exception) {
            Log.e(TAG, "startForeground failed (including two-arg fallback)", fallbackErr)
            Toast.makeText(this, "无法启动悬浮前台服务，请检查系统后台启动限制", Toast.LENGTH_LONG).show()
            false
        }
    }

    private fun overlayWindowType(): Int =
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
            WindowManager.LayoutParams.TYPE_APPLICATION_OVERLAY
        } else {
            @Suppress("DEPRECATION")
            WindowManager.LayoutParams.TYPE_PHONE
        }

    private fun openTranslationCard() {
        OverlayBridge.dismissActiveCard(except = this)
        if (cardView != null) {
            cardView?.let { existing ->
                existing.runOnceFocused {
                    val clip = readClipboardText()
                    if (!clip.isNullOrBlank()) {
                        existing.startLookup(clip, forceOnline = false, rememberClip = true)
                    } else {
                        existing.showEmptyClipboardState()
                    }
                }
            }
            return
        }

        val card = OverlayCardView(
            context = this,
            showPasteAction = true,
            onRequestReadClipboard = { readClipboardText() },
            onDismiss = {
                OverlayBridge.unregisterActiveCard(this)
                removeCardView()
                stopSelf()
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
            softInputMode = WindowManager.LayoutParams.SOFT_INPUT_ADJUST_NOTHING
        }

        try {
            wm.addView(card, params)
        } catch (e: Exception) {
            Log.e(TAG, "openTranslationCard addView failed", e)
            cardView = null
            OverlayBridge.unregisterActiveCard(this)
            Toast.makeText(this, "无法弹出翻译卡片，请检查悬浮窗权限", Toast.LENGTH_SHORT).show()
            stopSelf()
            return
        }

        cardView = card
        OverlayBridge.registerActiveCard(this) { card.dismissAnimated() }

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
        try {
            wm.removeViewImmediate(c)
        } catch (e: Exception) {
            Log.w(TAG, "removeCardView failed", e)
        }
    }

    private fun readClipboardText(): String? {
        val cm = getSystemService(Context.CLIPBOARD_SERVICE) as? ClipboardManager ?: return null
        val clip = cm.primaryClip ?: return null
        if (clip.itemCount <= 0) return null
        return clip.getItemAt(0).coerceToText(this)?.toString()?.trim()?.takeIf { it.isNotEmpty() }
    }
}
