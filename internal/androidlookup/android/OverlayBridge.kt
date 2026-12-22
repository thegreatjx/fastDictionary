package dev.mygo

import android.content.ComponentName
import android.content.Context
import android.content.Intent
import android.net.Uri
import android.os.Build
import android.os.Handler
import android.os.Looper
import android.provider.Settings
import android.service.quicksettings.TileService
import android.speech.tts.TextToSpeech
import org.json.JSONArray
import org.json.JSONObject
import java.util.Locale
import java.util.concurrent.atomic.AtomicBoolean
import java.util.concurrent.atomic.AtomicLong

internal data class OverlayRuntimeConfig(
    val theme: String = "classic",
    val targetLang: String = "zh-Hans",
    val targetLangLabel: String = "简体中文",
    val engineMode: String = "race",
    val preferUS: Boolean = true,
)

internal data class OverlayLookupResult(
    val reqId: Long,
    val source: String,
    val mode: String,
    val translation: String,
    val phonetic: String,
    val explains: List<String>,
    val exchange: String,
    val tag: String,
    val engine: String,
    val elapsedMs: Long,
    val detectedLang: String,
    val targetLang: String,
    val saved: Boolean,
    val offline: Boolean,
    val error: String,
) {
    val copyText: String
        get() = when {
            mode == "word" && explains.isNotEmpty() -> explains.joinToString("\n")
            translation.isNotBlank() -> translation
            else -> source
        }

    val definitionSummary: String
        get() = when {
            explains.isNotEmpty() -> explains.joinToString("；")
            else -> translation
        }
}

internal data class OverlayVocabResult(
    val reqId: Long,
    val term: String,
    val saved: Boolean,
    val message: String,
)

/**
 * Process-wide coordinator between Android native overlay components (FloatingOverlayService,
 * ProcessTextActivity, FloatingTileService) and the Go runtime via MyGo's PluginHost.
 */
internal object OverlayBridge {
    private const val PLUGIN_ID = "androidlookup"
    private const val LOOKUP_TIMEOUT_MS = 9000L

    private val mainHandler = Handler(Looper.getMainLooper())
    private val lock = Any()
    private val reqCounter = AtomicLong(1L)

    @Volatile
    private var goReady = false

    val serviceRunning = AtomicBoolean(false)

    @Volatile
    var runtimeConfig = OverlayRuntimeConfig()
        private set

    // Last clipboard result cache for instant 0ms re-open on unchanged text.
    @Volatile
    var lastClipText: String = ""
        private set

    @Volatile
    var lastClipResult: OverlayLookupResult? = null
        private set

    private data class QueuedEvent(val name: String, val payload: JSONObject)

    private val pendingEvents = ArrayList<QueuedEvent>()
    private val lookupCallbacks = HashMap<Long, (OverlayLookupResult) -> Unit>()
    private val lookupTimeouts = HashMap<Long, Runnable>()
    private val vocabCallbacks = HashMap<Long, (OverlayVocabResult) -> Unit>()
    private val configListeners = ArrayList<(OverlayRuntimeConfig) -> Unit>()

    // Shared Android TTS engine across main app and overlay card.
    private var tts: TextToSpeech? = null
    private var ttsReady = false
    private var ttsInitializing = false
    private var pendingSpeakText: String? = null
    private var pendingSpeakUS: Boolean = true
    private var pendingSpeakReply: PluginReply? = null

    fun loadPersistedConfig(ctx: Context): OverlayRuntimeConfig {
        val cfg = runtimeConfig
        if (!goReady) {
            val loaded = OverlayRuntimeConfig(
                theme = OverlayPrefs.loadTheme(ctx),
                targetLangLabel = OverlayPrefs.loadTargetLabel(ctx),
                preferUS = OverlayPrefs.loadPreferUS(ctx),
            )
            runtimeConfig = loaded
            return loaded
        }
        return cfg
    }

    fun addConfigListener(listener: (OverlayRuntimeConfig) -> Unit) {
        synchronized(lock) {
            if (!configListeners.contains(listener)) {
                configListeners.add(listener)
            }
        }
    }

    fun removeConfigListener(listener: (OverlayRuntimeConfig) -> Unit) {
        synchronized(lock) {
            configListeners.remove(listener)
        }
    }

    fun onGoReady(ctx: Context, args: JSONObject) {
        updateConfig(ctx, args)
        val toFlush: List<QueuedEvent>
        synchronized(lock) {
            goReady = true
            toFlush = ArrayList(pendingEvents)
            pendingEvents.clear()
        }
        for (ev in toFlush) {
            PluginHost.emit(PLUGIN_ID, ev.name, ev.payload)
        }
        emitOverlayState(ctx)
    }

    fun updateConfig(ctx: Context, args: JSONObject) {
        val prev = runtimeConfig
        val next = OverlayRuntimeConfig(
            theme = args.optString("theme", prev.theme).ifBlank { prev.theme },
            targetLang = args.optString("targetLang", prev.targetLang).ifBlank { prev.targetLang },
            targetLangLabel = args.optString("targetLangLabel", prev.targetLangLabel).ifBlank { prev.targetLangLabel },
            engineMode = args.optString("engineMode", prev.engineMode).ifBlank { prev.engineMode },
            preferUS = if (args.has("preferUS")) args.optBoolean("preferUS", prev.preferUS) else prev.preferUS,
        )
        runtimeConfig = next
        OverlayPrefs.saveConfig(ctx, next.theme, next.targetLangLabel, next.preferUS)
        if (prev.targetLang != next.targetLang || prev.engineMode != next.engineMode) {
            // Invalidate clip shortcut cache when target language or engine changes.
            lastClipResult = null
        }
        val listeners = synchronized(lock) { ArrayList(configListeners) }
        mainHandler.post {
            for (l in listeners) {
                runCatching { l(next) }
            }
        }
    }

    fun ensureGoStarted(ctx: Context) {
        if (goReady) return
        val appCtx = ctx.applicationContext
        val start = Runnable {
            runCatching { HostImpl.startHeadless(appCtx) }
        }
        if (Looper.myLooper() == Looper.getMainLooper()) {
            start.run()
        } else {
            mainHandler.post(start)
        }
    }

    private fun emitOrQueue(ctx: Context, name: String, payload: JSONObject) {
        ensureGoStarted(ctx)
        val readyNow = synchronized(lock) {
            if (!goReady) {
                pendingEvents.add(QueuedEvent(name, payload))
                false
            } else {
                true
            }
        }
        if (readyNow) {
            PluginHost.emit(PLUGIN_ID, name, payload)
        }
    }

    fun requestLookup(
        ctx: Context,
        rawText: String,
        forceOnline: Boolean = false,
        rememberClip: Boolean = false,
        onResult: (OverlayLookupResult) -> Unit,
    ): Long {
        val text = rawText.trim()
        val reqId = reqCounter.getAndIncrement()

        if (!forceOnline && rememberClip && text.isNotEmpty() && text == lastClipText) {
            val cached = lastClipResult
            if (cached != null && cached.error.isEmpty()) {
                mainHandler.post { onResult(cached.copy(reqId = reqId)) }
                return reqId
            }
        }

        val timeoutRunnable = Runnable {
            val cb = synchronized(lock) {
                lookupTimeouts.remove(reqId)
                lookupCallbacks.remove(reqId)
            }
            cb?.invoke(
                OverlayLookupResult(
                    reqId = reqId,
                    source = text,
                    mode = "translate",
                    translation = "",
                    phonetic = "",
                    explains = emptyList(),
                    exchange = "",
                    tag = "",
                    engine = "",
                    elapsedMs = LOOKUP_TIMEOUT_MS,
                    detectedLang = "",
                    targetLang = runtimeConfig.targetLangLabel,
                    saved = false,
                    offline = false,
                    error = "响应超时，请点击重试",
                )
            )
        }

        synchronized(lock) {
            lookupCallbacks[reqId] = { res ->
                if (rememberClip && res.error.isEmpty() && text.isNotEmpty()) {
                    lastClipText = text
                    lastClipResult = res
                }
                onResult(res)
            }
            lookupTimeouts[reqId] = timeoutRunnable
        }
        mainHandler.postDelayed(timeoutRunnable, LOOKUP_TIMEOUT_MS)

        val payload = JSONObject()
            .put("reqId", reqId)
            .put("text", text)
            .put("forceOnline", forceOnline)
        emitOrQueue(ctx, "overlay_lookup", payload)
        return reqId
    }

    fun cancelLookup(reqId: Long) {
        synchronized(lock) {
            lookupCallbacks.remove(reqId)
            lookupTimeouts.remove(reqId)?.let { mainHandler.removeCallbacks(it) }
        }
    }

    fun deliverLookup(args: JSONObject) {
        val reqId = args.optLong("reqId", 0L)
        val explains = ArrayList<String>()
        val arr: JSONArray? = args.optJSONArray("explains")
        if (arr != null) {
            for (i in 0 until arr.length()) {
                val item = arr.optString(i, "").trim()
                if (item.isNotEmpty()) explains.add(item)
            }
        }
        val res = OverlayLookupResult(
            reqId = reqId,
            source = args.optString("source", ""),
            mode = args.optString("mode", "translate"),
            translation = args.optString("translation", ""),
            phonetic = args.optString("phonetic", ""),
            explains = explains,
            exchange = args.optString("exchange", ""),
            tag = args.optString("tag", ""),
            engine = args.optString("engine", ""),
            elapsedMs = args.optLong("elapsedMs", 0L),
            detectedLang = args.optString("detectedLang", ""),
            targetLang = args.optString("targetLang", ""),
            saved = args.optBoolean("saved", false),
            offline = args.optBoolean("offline", false),
            error = args.optString("error", ""),
        )
        val cb = synchronized(lock) {
            lookupTimeouts.remove(reqId)?.let { mainHandler.removeCallbacks(it) }
            lookupCallbacks.remove(reqId)
        }
        if (cb != null) {
            mainHandler.post { cb(res) }
        }
    }

    fun toggleVocab(
        ctx: Context,
        term: String,
        phonetic: String,
        definition: String,
        onResult: (OverlayVocabResult) -> Unit,
    ): Long {
        val reqId = reqCounter.getAndIncrement()
        synchronized(lock) {
            vocabCallbacks[reqId] = { res ->
                val cached = lastClipResult
                if (cached != null && cached.source.equals(res.term, ignoreCase = true)) {
                    lastClipResult = cached.copy(saved = res.saved)
                }
                onResult(res)
            }
        }
        val payload = JSONObject()
            .put("reqId", reqId)
            .put("term", term)
            .put("phonetic", phonetic)
            .put("definition", definition)
        emitOrQueue(ctx, "overlay_vocab", payload)
        return reqId
    }

    fun deliverVocab(args: JSONObject) {
        val reqId = args.optLong("reqId", 0L)
        val res = OverlayVocabResult(
            reqId = reqId,
            term = args.optString("term", ""),
            saved = args.optBoolean("saved", false),
            message = args.optString("message", ""),
        )
        val cb = synchronized(lock) { vocabCallbacks.remove(reqId) }
        if (cb != null) {
            mainHandler.post { cb(res) }
        }
    }

    fun hasOverlayPermission(ctx: Context): Boolean =
        Settings.canDrawOverlays(ctx.applicationContext)

    fun openOverlayPermissionSettings(ctx: Context) {
        val intent = Intent(
            Settings.ACTION_MANAGE_OVERLAY_PERMISSION,
            Uri.parse("package:${ctx.packageName}"),
        ).apply {
            addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
        }
        runCatching { ctx.startActivity(intent) }
    }

    fun statusJson(ctx: Context): JSONObject = JSONObject()
        .put("hasPermission", hasOverlayPermission(ctx))
        .put("running", serviceRunning.get())

    fun startFloatingService(ctx: Context): Boolean {
        val appCtx = ctx.applicationContext
        if (!hasOverlayPermission(appCtx)) {
            openOverlayPermissionSettings(appCtx)
            return false
        }
        val intent = Intent(appCtx, FloatingOverlayService::class.java).apply {
            action = FloatingOverlayService.ACTION_START
        }
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
            appCtx.startForegroundService(intent)
        } else {
            appCtx.startService(intent)
        }
        return true
    }

    fun stopFloatingService(ctx: Context) {
        val appCtx = ctx.applicationContext
        appCtx.stopService(Intent(appCtx, FloatingOverlayService::class.java))
    }

    fun onServiceStateChanged(ctx: Context, running: Boolean) {
        serviceRunning.set(running)
        emitOverlayState(ctx)
        requestTileRefresh(ctx)
    }

    fun emitOverlayState(ctx: Context) {
        val status = statusJson(ctx)
        if (goReady) {
            PluginHost.emit(PLUGIN_ID, "overlay_state", status)
        }
    }

    fun requestTileRefresh(ctx: Context) {
        runCatching {
            TileService.requestListeningState(
                ctx.applicationContext,
                ComponentName(ctx.applicationContext, FloatingTileService::class.java),
            )
        }
    }

    fun openInMainApp(ctx: Context, rawText: String) {
        val trimmed = rawText.trim()
        val target = if (trimmed.isNotEmpty()) {
            val clipped = if (trimmed.length > 4000) trimmed.substring(0, 4000) else trimmed
            val uri = Uri.Builder()
                .scheme("fastdict")
                .authority("lookup")
                .appendQueryParameter("text", clipped)
                .appendQueryParameter("ts", System.currentTimeMillis().toString())
                .build()
            Intent(Intent.ACTION_VIEW, uri)
        } else {
            Intent(Intent.ACTION_MAIN)
        }.apply {
            setClass(ctx.applicationContext, MyGoActivity::class.java)
            addFlags(Intent.FLAG_ACTIVITY_NEW_TASK or Intent.FLAG_ACTIVITY_SINGLE_TOP or Intent.FLAG_ACTIVITY_CLEAR_TOP)
        }
        runCatching { ctx.startActivity(target) }
    }

    // --- Shared Android TTS ---

    private fun ensureTTSLocked(ctx: Context) {
        if (tts != null || ttsInitializing) return
        val appCtx = ctx.applicationContext
        ttsInitializing = true
        var created: TextToSpeech? = null
        created = TextToSpeech(appCtx) { status ->
            mainHandler.post {
                val reply: PluginReply?
                val text: String?
                val us: Boolean
                synchronized(lock) {
                    ttsInitializing = false
                    reply = pendingSpeakReply
                    pendingSpeakReply = null
                    text = pendingSpeakText
                    us = pendingSpeakUS
                    pendingSpeakText = null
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
                    val ok = speakNowLockedOrSafe(text, us)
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

    private fun speakNowLockedOrSafe(text: String, us: Boolean): Boolean {
        val engine = synchronized(lock) { if (ttsReady) tts else null } ?: return false
        val locale = if (us) Locale.US else Locale.UK
        val langRes = engine.setLanguage(locale)
        if (langRes == TextToSpeech.LANG_MISSING_DATA || langRes == TextToSpeech.LANG_NOT_SUPPORTED) {
            return false
        }
        return engine.speak(text, TextToSpeech.QUEUE_FLUSH, null, "fd-tts") == TextToSpeech.SUCCESS
    }

    fun speak(ctx: Context, rawText: String, us: Boolean, reply: PluginReply? = null) {
        val text = rawText.trim()
        if (text.isEmpty()) {
            reply?.success(null)
            return
        }
        val readyNow: Boolean
        val hasEngine: Boolean
        synchronized(lock) {
            ensureTTSLocked(ctx)
            readyNow = ttsReady
            hasEngine = tts != null
            if (!readyNow && hasEngine) {
                pendingSpeakReply?.failure(PluginFailure("tts_superseded", "Superseded by newer speak request"))
                pendingSpeakText = text
                pendingSpeakUS = us
                pendingSpeakReply = reply
            }
        }
        if (!hasEngine) {
            reply?.failure(PluginFailure("tts_unavailable", "Android TTS context unavailable"))
            return
        }
        if (readyNow) {
            if (speakNowLockedOrSafe(text, us)) {
                reply?.success(null)
            } else {
                reply?.failure(PluginFailure("tts_unavailable", "English TTS voice unavailable"))
            }
        }
    }

    fun stopSpeak() {
        val oldReply: PluginReply?
        val engine: TextToSpeech?
        synchronized(lock) {
            pendingSpeakText = null
            oldReply = pendingSpeakReply
            pendingSpeakReply = null
            engine = tts
        }
        oldReply?.failure(PluginFailure("tts_stopped", "Stopped"))
        runCatching { engine?.stop() }
    }
}
