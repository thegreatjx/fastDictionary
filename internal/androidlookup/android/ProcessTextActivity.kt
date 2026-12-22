package dev.mygo

import android.app.Activity
import android.content.Intent
import android.graphics.Color
import android.os.Build
import android.os.Bundle
import android.view.View
import android.view.WindowManager
import org.json.JSONObject

class ProcessTextPlugin : MyGoPlugin {
    override fun call(method: String, args: JSONObject, reply: PluginReply) {
        val ctx = runCatching { PluginHost.context }.getOrNull()
        if (ctx == null) {
            reply.failure(PluginFailure("no_context", "Android plugin context unavailable"))
            return
        }
        when (method) {
            "ready" -> {
                OverlayBridge.onGoReady(ctx, args)
                reply.success(OverlayBridge.statusJson(ctx))
            }
            "sync_config" -> {
                OverlayBridge.updateConfig(ctx, args)
                reply.success(null)
            }
            "overlay_status" -> {
                reply.success(OverlayBridge.statusJson(ctx))
            }
            "request_overlay_permission" -> {
                OverlayBridge.openOverlayPermissionSettings(ctx)
                reply.success(OverlayBridge.statusJson(ctx))
            }
            "set_floating_enabled" -> {
                val enabled = args.optBoolean("enabled", false)
                if (enabled) {
                    OverlayBridge.startFloatingService(ctx)
                } else {
                    OverlayBridge.stopFloatingService(ctx)
                }
                reply.success(OverlayBridge.statusJson(ctx))
            }
            "deliver_lookup" -> {
                OverlayBridge.deliverLookup(args)
                reply.success(null)
            }
            "deliver_vocab" -> {
                OverlayBridge.deliverVocab(args)
                reply.success(null)
            }
            "speak" -> {
                val text = args.optString("text", "").trim()
                val us = args.optBoolean("us", true)
                OverlayBridge.speak(ctx, text, us, reply)
            }
            "stop" -> {
                OverlayBridge.stopSpeak()
                reply.success(null)
            }
            else -> reply.success(null)
        }
    }
}

/**
 * In-place translucent popup card triggered by Android's system text selection menu
 * (ACTION_PROCESS_TEXT) or Share sheet (ACTION_SEND). Keeps the user inside their
 * current app instead of switching away to the full-screen main Activity.
 */
class ProcessTextActivity : Activity() {
    private var cardView: OverlayCardView? = null

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)

        window.apply {
            clearFlags(WindowManager.LayoutParams.FLAG_TRANSLUCENT_STATUS)
            addFlags(WindowManager.LayoutParams.FLAG_DRAWS_SYSTEM_BAR_BACKGROUNDS)
            statusBarColor = Color.TRANSPARENT
            navigationBarColor = Color.TRANSPARENT
            @Suppress("DEPRECATION")
            decorView.systemUiVisibility =
                View.SYSTEM_UI_FLAG_LAYOUT_STABLE or View.SYSTEM_UI_FLAG_LAYOUT_FULLSCREEN
        }

        val raw = extractIncomingText(intent)
        if (raw.isNullOrEmpty()) {
            finishWithoutTransition()
            return
        }

        val clipped = if (raw.length > 4000) raw.substring(0, 4000) else raw
        OverlayBridge.ensureGoStarted(this)

        val card = OverlayCardView(
            context = this,
            showPasteAction = false,
            onDismiss = { finishWithoutTransition() },
        )
        cardView = card
        setContentView(card)
        card.startLookup(clipped, forceOnline = false, rememberClip = false)
    }

    override fun onNewIntent(intent: Intent) {
        super.onNewIntent(intent)
        val raw = extractIncomingText(intent) ?: return
        val clipped = if (raw.length > 4000) raw.substring(0, 4000) else raw
        cardView?.startLookup(clipped, forceOnline = false, rememberClip = false)
    }

    @Deprecated("Deprecated in Java")
    override fun onBackPressed() {
        val card = cardView
        if (card != null) {
            card.dismissAnimated()
        } else {
            finishWithoutTransition()
        }
    }

    private fun extractIncomingText(intent: Intent?): String? {
        return when (intent?.action) {
            Intent.ACTION_PROCESS_TEXT -> intent.getCharSequenceExtra(Intent.EXTRA_PROCESS_TEXT)?.toString()
            Intent.ACTION_SEND -> intent.getStringExtra(Intent.EXTRA_TEXT)
            else -> null
        }?.trim()
    }

    private fun finishWithoutTransition() {
        finish()
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.UPSIDE_DOWN_CAKE) {
            overrideActivityTransition(OVERRIDE_TRANSITION_CLOSE, 0, 0)
        } else {
            @Suppress("DEPRECATION")
            overridePendingTransition(0, 0)
        }
    }
}
