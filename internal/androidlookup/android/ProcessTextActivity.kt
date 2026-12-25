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
        val ctx = try {
            PluginHost.context
        } catch (_: Exception) {
            null
        }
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
				OverlayBridge.stopFloatingService(ctx)
                if (enabled) {
					OverlayBridge.openTileCard(ctx)
                }
                reply.success(OverlayBridge.statusJson(ctx))
            }
            "get_entry_mode" -> {
                val mode = OverlayBridge.getEntryMode(ctx)
                reply.success(JSONObject().put("mode", mode))
            }
            "set_entry_mode" -> {
                val mode = args.optString("mode", OverlayTokens.ENTRY_MODE_TILE)
                reply.success(OverlayBridge.setEntryMode(ctx, mode))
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
                val lang = args.optString("lang", "")
                OverlayBridge.speak(ctx, text, us, reply, lang)
            }
            "stop" -> {
                OverlayBridge.stopSpeak()
                reply.success(null)
            }
            else -> reply.success(null)
        }
    }
}

class ProcessTextActivity : Activity() {
    private var cardView: OverlayCardView? = null

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)

        window.apply {
            clearFlags(WindowManager.LayoutParams.FLAG_TRANSLUCENT_STATUS)
            addFlags(WindowManager.LayoutParams.FLAG_DRAWS_SYSTEM_BAR_BACKGROUNDS)
            statusBarColor = Color.TRANSPARENT
            navigationBarColor = Color.TRANSPARENT
            setSoftInputMode(WindowManager.LayoutParams.SOFT_INPUT_ADJUST_NOTHING)
            decorView.disableDefaultFocusHighlight()
            @Suppress("DEPRECATION")
            decorView.systemUiVisibility =
                View.SYSTEM_UI_FLAG_LAYOUT_STABLE or View.SYSTEM_UI_FLAG_LAYOUT_FULLSCREEN
        }

        OverlayBridge.dismissActiveCard(except = this)
        OverlayBridge.ensureGoStarted(this)

        val card = OverlayCardView(
            context = this,
            showPasteAction = false,
            onDismiss = {
                OverlayBridge.unregisterActiveCard(this)
                finishWithoutTransition()
            },
        )
        cardView = card
        OverlayBridge.registerActiveCard(this) { card.dismissAnimated() }
        setContentView(card)

        dispatchIncomingIntent(intent)
    }

    override fun onNewIntent(intent: Intent) {
        super.onNewIntent(intent)
        setIntent(intent)
        OverlayBridge.dismissActiveCard(except = this)
        cardView?.let { OverlayBridge.registerActiveCard(this) { it.dismissAnimated() } }
        dispatchIncomingIntent(intent)
    }

    override fun onDestroy() {
        OverlayBridge.unregisterActiveCard(this)
        cardView = null
        super.onDestroy()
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

    private fun dispatchIncomingIntent(intent: Intent?) {
        val card = cardView ?: return
        val raw = extractIncomingText(intent)
        if (raw.isNullOrEmpty()) {
            card.showEmptyClipboardState()
            return
        }
        val clipped = if (raw.length > 4000) raw.substring(0, 4000) else raw
        card.startLookup(clipped, forceOnline = false, rememberClip = false)
    }

    private fun extractIncomingText(intent: Intent?): String? {
        return when (intent?.action) {
            Intent.ACTION_PROCESS_TEXT -> intent.getCharSequenceExtra(Intent.EXTRA_PROCESS_TEXT)?.toString()
            Intent.ACTION_SEND -> intent.getCharSequenceExtra(Intent.EXTRA_TEXT)?.toString()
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
