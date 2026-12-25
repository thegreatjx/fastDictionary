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
import android.util.Log
import org.json.JSONArray
import org.json.JSONObject
import java.util.Locale
import java.util.concurrent.atomic.AtomicBoolean
import java.util.concurrent.atomic.AtomicLong

internal data class OverlayRuntimeConfig(
    val theme: String = "sky",
    val targetLang: String = "zh-Hans",
    val targetLangLabel: String = "简体中文",
    val engineMode: String = "race",
    val preferUS: Boolean = true,
    val palette: OverlayPalette = OverlayThemes.skyFallback,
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
    val error: String = "",
)

internal object OverlayBridge {
    private const val TAG = "FastDictOverlay"
    private const val PLUGIN_ID = "androidlookup"
    private const val LOOKUP_TIMEOUT_MS = 9000L
    private const val VOCAB_TIMEOUT_MS = 6000L

    private val mainHandler = Handler(Looper.getMainLooper())
    private val lock = Any()
    private val reqCounter = AtomicLong(1L)

    @Volatile
    private var goReady = false

    val serviceRunning = AtomicBoolean(false)

    @Volatile
    var runtimeConfig = OverlayRuntimeConfig()
        private set

    private data class ClipCacheEntry(
        val text: String,
        val targetLang: String,
        val engineMode: String,
        val forceOnline: Boolean,
        val result: OverlayLookupResult,
    )

    @Volatile
    private var lastClipCache: ClipCacheEntry? = null

    @Volatile
    private var activeCardOwner: Any? = null

    @Volatile
    private var activeCardDismiss: (() -> Unit)? = null

    private data class QueuedEvent(val name: String, val payload: JSONObject)

    private val pendingEvents = ArrayList<QueuedEvent>()
    private val lookupCallbacks = HashMap<Long, (OverlayLookupResult) -> Unit>()
    private val lookupTimeouts = HashMap<Long, Runnable>()
    private val vocabCallbacks = HashMap<Long, (OverlayVocabResult) -> Unit>()
    private val vocabTimeouts = HashMap<Long, Runnable>()
    private val configListeners = ArrayList<(OverlayRuntimeConfig) -> Unit>()

    private var tts: TextToSpeech? = null
    private var ttsReady = false
    private var ttsInitializing = false
    private var pendingSpeakText: String? = null
    private var pendingSpeakUS: Boolean = true
    private var pendingSpeakLang: String = ""
    private var pendingSpeakReply: PluginReply? = null

    fun registerActiveCard(owner: Any, dismiss: () -> Unit) {
        synchronized(lock) {
            activeCardOwner = owner
            activeCardDismiss = dismiss
        }
    }

    fun unregisterActiveCard(owner: Any) {
        synchronized(lock) {
            if (activeCardOwner === owner) {
                activeCardOwner = null
                activeCardDismiss = null
            }
        }
    }

    fun dismissActiveCard(except: Any? = null) {
        val dismiss: (() -> Unit)? = synchronized(lock) {
            if (activeCardOwner != null && activeCardOwner !== except) {
                val cb = activeCardDismiss
                activeCardOwner = null
                activeCardDismiss = null
                cb
            } else {
                null
            }
        }
        if (dismiss != null) {
            if (Looper.myLooper() == Looper.getMainLooper()) {
                try {
                    dismiss()
                } catch (e: Exception) {
                    Log.e(TAG, "dismissActiveCard failed", e)
                }
            } else {
                mainHandler.post {
                    try {
                        dismiss()
                    } catch (e: Exception) {
                        Log.e(TAG, "dismissActiveCard failed", e)
                    }
                }
            }
        }
    }

    fun loadPersistedConfig(ctx: Context): OverlayRuntimeConfig {
        val cfg = runtimeConfig
        if (!goReady) {
            val theme = OverlayPrefs.loadTheme(ctx)
            val loaded = OverlayRuntimeConfig(
                theme = theme,
                targetLang = OverlayPrefs.loadTargetLang(ctx),
                targetLangLabel = OverlayPrefs.loadTargetLabel(ctx),
                engineMode = OverlayPrefs.loadEngineMode(ctx),
                preferUS = OverlayPrefs.loadPreferUS(ctx),
                palette = OverlayThemes.parsePaletteJson(theme, OverlayPrefs.loadColorsJson(ctx)),
            )
            runtimeConfig = loaded
            return loaded
        }
        return cfg
    }

    fun getEntryMode(ctx: Context): String {
        if (serviceRunning.get()) {
            stopFloatingService(ctx)
        }
        return OverlayPrefs.loadEntryMode(ctx)
    }

    fun setEntryMode(ctx: Context, mode: String): JSONObject {
        val normalized = OverlayPrefs.normalizeEntryMode(mode)
        OverlayPrefs.saveEntryMode(ctx, normalized)
        stopFloatingService(ctx)
        requestTileRefresh(ctx)
        return statusJson(ctx)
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
        val nextTheme = OverlayThemes.normalizeThemeId(args.optString("theme", prev.theme))
        val colorsObj = args.optJSONObject("colors")
        val nextPalette = when {
            colorsObj != null -> OverlayThemes.parsePalette(nextTheme, colorsObj)
            prev.palette.id == nextTheme -> with(OverlayThemes) { prev.palette.ensurePaperNoWhite() }
            else -> OverlayThemes.parsePalette(nextTheme, null)
        }
        val next = OverlayRuntimeConfig(
            theme = nextTheme,
            targetLang = args.optString("targetLang", prev.targetLang).ifBlank { prev.targetLang },
            targetLangLabel = args.optString("targetLangLabel", prev.targetLangLabel).ifBlank { prev.targetLangLabel },
            engineMode = args.optString("engineMode", prev.engineMode).ifBlank { prev.engineMode },
            preferUS = if (args.has("preferUS")) args.optBoolean("preferUS", prev.preferUS) else prev.preferUS,
            palette = nextPalette,
        )
        runtimeConfig = next
        OverlayPrefs.saveConfig(
            ctx,
            next.theme,
            next.targetLang,
            next.targetLangLabel,
            next.engineMode,
            next.preferUS,
            colorsObj?.toString(),
        )
        if (prev.targetLang != next.targetLang || prev.engineMode != next.engineMode) {
            lastClipCache = null
        }
        val listeners = synchronized(lock) { ArrayList(configListeners) }
        mainHandler.post {
            for (l in listeners) {
                try {
                    l(next)
                } catch (e: Exception) {
                    Log.e(TAG, "configListener error", e)
                }
            }
        }
    }

    fun ensureGoStarted(ctx: Context) {
        if (goReady) return
        val appCtx = ctx.applicationContext
        val start = Runnable {
            try {
                HostImpl.startHeadless(appCtx)
            } catch (e: Exception) {
                Log.e(TAG, "startHeadless failed", e)
            }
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

    private fun cacheMatches(entry: ClipCacheEntry, text: String, cfg: OverlayRuntimeConfig): Boolean {
        return entry.text == text &&
            entry.targetLang == cfg.targetLang &&
            entry.engineMode == cfg.engineMode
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
        val cfg = runtimeConfig

        if (!forceOnline && rememberClip && text.isNotEmpty()) {
            val cached = lastClipCache
            if (cached != null && cacheMatches(cached, text, cfg) && cached.result.error.isEmpty()) {
                mainHandler.post { onResult(cached.result.copy(reqId = reqId)) }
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
                    error = "响应超时，请点击重试翻译",
                ),
            )
        }

        synchronized(lock) {
            lookupCallbacks[reqId] = { res ->
                if (res.error.isEmpty() && text.isNotEmpty() && (rememberClip || forceOnline)) {
                    val existing = lastClipCache
                    val shouldUpdate = rememberClip || (existing != null && cacheMatches(existing, text, cfg))
                    if (shouldUpdate) {
                        lastClipCache = ClipCacheEntry(
                            text = text,
                            targetLang = cfg.targetLang,
                            engineMode = cfg.engineMode,
                            forceOnline = forceOnline,
                            result = res,
                        )
                    }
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
        val timeoutRunnable = Runnable {
            val cb = synchronized(lock) {
                vocabTimeouts.remove(reqId)
                vocabCallbacks.remove(reqId)
            }
            cb?.invoke(
                OverlayVocabResult(
                    reqId = reqId,
                    term = term,
                    saved = false,
                    message = "",
                    error = "收藏超时，请重试",
                ),
            )
        }
        synchronized(lock) {
            vocabCallbacks[reqId] = { res ->
                if (res.error.isEmpty()) {
                    val cached = lastClipCache
                    if (cached != null && cached.result.source.equals(res.term, ignoreCase = true)) {
                        lastClipCache = cached.copy(result = cached.result.copy(saved = res.saved))
                    }
                }
                onResult(res)
            }
            vocabTimeouts[reqId] = timeoutRunnable
        }
        mainHandler.postDelayed(timeoutRunnable, VOCAB_TIMEOUT_MS)

        val payload = JSONObject()
            .put("reqId", reqId)
            .put("term", term)
            .put("phonetic", phonetic)
            .put("definition", definition)
        emitOrQueue(ctx, "overlay_vocab", payload)
        return reqId
    }

    fun cancelVocab(reqId: Long) {
        synchronized(lock) {
            vocabCallbacks.remove(reqId)
            vocabTimeouts.remove(reqId)?.let { mainHandler.removeCallbacks(it) }
        }
    }

    fun deliverVocab(args: JSONObject) {
        val reqId = args.optLong("reqId", 0L)
        val res = OverlayVocabResult(
            reqId = reqId,
            term = args.optString("term", ""),
            saved = args.optBoolean("saved", false),
            message = args.optString("message", ""),
            error = args.optString("error", ""),
        )
        val cb = synchronized(lock) {
            vocabTimeouts.remove(reqId)?.let { mainHandler.removeCallbacks(it) }
            vocabCallbacks.remove(reqId)
        }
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
        try {
            ctx.startActivity(intent)
        } catch (e: Exception) {
            Log.e(TAG, "openOverlayPermissionSettings failed", e)
        }
    }

    fun statusJson(ctx: Context): JSONObject = JSONObject()
        .put("hasPermission", hasOverlayPermission(ctx))
        .put("running", serviceRunning.get())

    fun openTileCard(ctx: Context): Boolean {
        val appCtx = ctx.applicationContext
        if (!hasOverlayPermission(appCtx)) {
            return false
        }
        val intent = Intent(appCtx, FloatingOverlayService::class.java).apply {
            action = FloatingOverlayService.ACTION_OPEN_CARD
            putExtra(FloatingOverlayService.EXTRA_NO_BALL, true)
        }
        return try {
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
                appCtx.startForegroundService(intent)
            } else {
                appCtx.startService(intent)
            }
            true
        } catch (e: Exception) {
            Log.e(TAG, "openTileCard failed", e)
            false
        }
    }

    fun stopFloatingService(ctx: Context) {
        val appCtx = ctx.applicationContext
        try {
            appCtx.stopService(Intent(appCtx, FloatingOverlayService::class.java))
        } catch (e: Exception) {
            Log.e(TAG, "stopFloatingService failed", e)
        }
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
        try {
            TileService.requestListeningState(
                ctx.applicationContext,
                ComponentName(ctx.applicationContext, FloatingTileService::class.java),
            )
        } catch (e: Exception) {
            Log.w(TAG, "requestTileRefresh failed", e)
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
        try {
            ctx.startActivity(target)
        } catch (e: Exception) {
            Log.e(TAG, "openInMainApp failed", e)
        }
    }

    // --- Shared Android TTS ---

    private fun resolveSpeechLocale(text: String, us: Boolean, langHint: String): Locale {
        val hint = langHint.lowercase().trim()
        when {
            hint.startsWith("zh") || hint.contains("中文") -> return Locale.SIMPLIFIED_CHINESE
            hint.startsWith("ja") || hint.contains("日") -> return Locale.JAPANESE
            hint.startsWith("ko") || hint.contains("韩") -> return Locale.KOREAN
        }
        var hasKana = false
        var hasHan = false
        for (ch in text) {
            if (ch in '\u3040'..'\u30ff') {
                hasKana = true
                break
            }
            if (ch in '\u4e00'..'\u9fff') {
                hasHan = true
            }
        }
        if (hasKana) return Locale.JAPANESE
        if (hasHan) return Locale.SIMPLIFIED_CHINESE
        return if (us) Locale.US else Locale.UK
    }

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
                val langHint: String
                synchronized(lock) {
                    ttsInitializing = false
                    reply = pendingSpeakReply
                    pendingSpeakReply = null
                    text = pendingSpeakText
                    us = pendingSpeakUS
                    langHint = pendingSpeakLang
                    pendingSpeakText = null
                    pendingSpeakLang = ""
                    if (status == TextToSpeech.SUCCESS) {
                        ttsReady = true
                    } else {
                        ttsReady = false
                        try {
                            created?.shutdown()
                        } catch (_: Exception) {
                        }
                        tts = null
                    }
                }
                if (status != TextToSpeech.SUCCESS) {
                    reply?.failure(PluginFailure("tts_init_failed", "Android TextToSpeech init failed"))
                    return@post
                }
                if (!text.isNullOrEmpty()) {
                    val ok = speakNowLockedOrSafe(text, us, langHint)
                    if (ok) {
                        reply?.success(null)
                    } else {
                        reply?.failure(PluginFailure("tts_unavailable", "语音引擎暂不支持当前语言"))
                    }
                } else {
                    reply?.success(null)
                }
            }
        }
        tts = created
    }

    private fun speakNowLockedOrSafe(text: String, us: Boolean, langHint: String): Boolean {
        val engine = synchronized(lock) { if (ttsReady) tts else null } ?: return false
        val locale = resolveSpeechLocale(text, us, langHint)
        val langRes = engine.setLanguage(locale)
        if (langRes == TextToSpeech.LANG_MISSING_DATA || langRes == TextToSpeech.LANG_NOT_SUPPORTED) {
            return false
        }
        return engine.speak(text, TextToSpeech.QUEUE_FLUSH, null, "fd-tts") == TextToSpeech.SUCCESS
    }

    fun speak(
        ctx: Context,
        rawText: String,
        us: Boolean,
        reply: PluginReply? = null,
        langHint: String = "",
        onDone: ((Boolean) -> Unit)? = null,
    ) {
        val text = rawText.trim()
        if (text.isEmpty()) {
            reply?.success(null)
            onDone?.invoke(false)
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
                pendingSpeakLang = langHint
                pendingSpeakReply = reply
            }
        }
        if (!hasEngine) {
            reply?.failure(PluginFailure("tts_unavailable", "Android TTS context unavailable"))
            onDone?.invoke(false)
            return
        }
        if (readyNow) {
            val ok = speakNowLockedOrSafe(text, us, langHint)
            if (ok) {
                reply?.success(null)
            } else {
                reply?.failure(PluginFailure("tts_unavailable", "语音引擎暂不支持当前语言"))
            }
            onDone?.invoke(ok)
        } else {
            onDone?.invoke(true)
        }
    }

    fun stopSpeak() {
        val oldReply: PluginReply?
        val engine: TextToSpeech?
        synchronized(lock) {
            pendingSpeakText = null
            pendingSpeakLang = ""
            oldReply = pendingSpeakReply
            pendingSpeakReply = null
            engine = tts
        }
        oldReply?.failure(PluginFailure("tts_stopped", "Stopped"))
        try {
            engine?.stop()
        } catch (_: Exception) {
        }
    }
}
