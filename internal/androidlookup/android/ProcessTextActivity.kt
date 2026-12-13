package dev.mygo

import android.app.Activity
import android.content.Intent
import android.net.Uri
import android.os.Bundle
import android.os.Handler
import android.os.Looper
import android.speech.tts.TextToSpeech
import org.json.JSONObject
import java.util.Locale

class ProcessTextPlugin : MyGoPlugin {
    private val mainHandler = Handler(Looper.getMainLooper())
    private val lock = Any()
    private var tts: TextToSpeech? = null
    private var ttsReady = false
    private var initializing = false
    private var pendingText: String? = null
    private var pendingUS: Boolean = true
    private var pendingReply: PluginReply? = null

    private fun ensureTTSLocked() {
        if (tts != null || initializing) return
        val ctx = try {
            PluginHost.context
        } catch (_: Throwable) {
            null
        } ?: return
        initializing = true
        var created: TextToSpeech? = null
        created = TextToSpeech(ctx) { status ->
            mainHandler.post {
                val reply: PluginReply?
                val text: String?
                val us: Boolean
                synchronized(lock) {
                    initializing = false
                    reply = pendingReply
                    pendingReply = null
                    text = pendingText
                    us = pendingUS
                    pendingText = null
                    if (status == TextToSpeech.SUCCESS) {
                        ttsReady = true
                    } else {
                        ttsReady = false
                        runCatching { created?.shutdown() }
                        tts = null
                    }
                }
                if (status != TextToSpeech.SUCCESS) {
                    reply?.failure(PluginFailure("tts_init_failed", "Android TextToSpeech init failed"))
                    return@post
                }
                if (!text.isNullOrEmpty()) {
                    val ok = speakNow(text, us)
                    if (ok) {
                        reply?.success(null)
                    } else {
                        reply?.failure(PluginFailure("tts_unavailable", "English TTS voice unavailable"))
                    }
                } else {
                    reply?.success(null)
                }
            }
        }
        tts = created
    }

    private fun speakNow(text: String, us: Boolean): Boolean {
        val engine = synchronized(lock) { if (ttsReady) tts else null } ?: return false
        val locale = if (us) Locale.US else Locale.UK
        val langRes = engine.setLanguage(locale)
        if (langRes == TextToSpeech.LANG_MISSING_DATA || langRes == TextToSpeech.LANG_NOT_SUPPORTED) {
            return false
        }
        return engine.speak(text, TextToSpeech.QUEUE_FLUSH, null, "fd-tts") == TextToSpeech.SUCCESS
    }

    override fun call(method: String, args: JSONObject, reply: PluginReply) {
        when (method) {
            "speak" -> {
                val text = args.optString("text", "").trim()
                val us = args.optBoolean("us", true)
                if (text.isEmpty()) {
                    reply.success(null)
                    return
                }
                val readyNow: Boolean
                val hasEngine: Boolean
                synchronized(lock) {
                    ensureTTSLocked()
                    readyNow = ttsReady
                    hasEngine = tts != null
                    if (!readyNow && hasEngine) {
                        pendingReply?.failure(PluginFailure("tts_superseded", "Superseded by newer speak request"))
                        pendingText = text
                        pendingUS = us
                        pendingReply = reply
                    }
                }
                if (!hasEngine) {
                    reply.failure(PluginFailure("tts_unavailable", "Android TTS context unavailable"))
                    return
                }
                if (readyNow) {
                    if (speakNow(text, us)) {
                        reply.success(null)
                    } else {
                        reply.failure(PluginFailure("tts_unavailable", "English TTS voice unavailable"))
                    }
                }
            }
            "stop" -> {
                val oldReply: PluginReply?
                val engine: TextToSpeech?
                synchronized(lock) {
                    pendingText = null
                    oldReply = pendingReply
                    pendingReply = null
                    engine = tts
                }
                oldReply?.failure(PluginFailure("tts_stopped", "Stopped"))
                runCatching { engine?.stop() }
                reply.success(null)
            }
            else -> reply.success(null)
        }
    }
}

class ProcessTextActivity : Activity() {
    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        val raw = when (intent?.action) {
            Intent.ACTION_PROCESS_TEXT -> intent.getCharSequenceExtra(Intent.EXTRA_PROCESS_TEXT)?.toString()
            Intent.ACTION_SEND -> intent.getStringExtra(Intent.EXTRA_TEXT)
            else -> null
        }?.trim()

        if (!raw.isNullOrEmpty()) {
            val clipped = if (raw.length > 4000) raw.substring(0, 4000) else raw
            val uri = Uri.Builder()
                .scheme("fastdict")
                .authority("lookup")
                .appendQueryParameter("text", clipped)
                .appendQueryParameter("ts", System.currentTimeMillis().toString())
                .build()
            val target = Intent(Intent.ACTION_VIEW, uri).apply {
                setClass(this@ProcessTextActivity, MyGoActivity::class.java)
                addFlags(Intent.FLAG_ACTIVITY_NEW_TASK or Intent.FLAG_ACTIVITY_SINGLE_TOP or Intent.FLAG_ACTIVITY_CLEAR_TOP)
            }
            startActivity(target)
        }
        finish()
    }
}
