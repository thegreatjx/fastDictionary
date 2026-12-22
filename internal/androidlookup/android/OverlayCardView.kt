package dev.mygo

import android.animation.Animator
import android.animation.AnimatorListenerAdapter
import android.content.ClipData
import android.content.ClipboardManager
import android.content.Context
import android.graphics.Color
import android.graphics.Typeface
import android.os.Handler
import android.os.Looper
import android.text.TextUtils
import android.util.TypedValue
import android.view.Gravity
import android.view.HapticFeedbackConstants
import android.view.KeyEvent
import android.view.View
import android.view.ViewGroup
import android.view.animation.DecelerateInterpolator
import android.view.inputmethod.EditorInfo
import android.widget.EditText
import android.widget.FrameLayout
import android.widget.LinearLayout
import android.widget.ProgressBar
import android.widget.ScrollView
import android.widget.TextView

/**
 * Refined native floating translation card shared by both:
 * 1) FloatingOverlayService (overlay window over any app, triggered by tapping the floating ball)
 * 2) ProcessTextActivity (translucent in-place popup triggered by system text selection / share)
 *
 * Pure Android Views with zero WebView overhead for <16ms first-frame open.
 */
internal class OverlayCardView(
    context: Context,
    private val showPasteAction: Boolean,
    private val onRequestReadClipboard: (() -> String?)? = null,
    private val onDismiss: () -> Unit,
) : FrameLayout(context) {

    private val mainHandler = Handler(Looper.getMainLooper())
    private var palette: OverlayPalette = OverlayThemes.resolve(OverlayBridge.loadPersistedConfig(context).theme)

    private val scrimView: View
    private val cardContainer: LinearLayout
    private val badgeText: TextView
    private val pasteBtn: TextView
    private val closeBtn: TextView
    private val sourceText: TextView
    private val sourceDivider: View
    private val contentScroll: ScrollView
    private val contentBody: LinearLayout
    private val actionDivider: View
    private val actionBar: LinearLayout

    private val speakBtn: TextView
    private val copyBtn: TextView
    private val saveBtn: TextView
    private val openBtn: TextView

    private var currentReqId: Long = 0L
    private var currentSource: String = ""
    private var currentResult: OverlayLookupResult? = null
    private var sourceExpanded: Boolean = false
    private var dismissed: Boolean = false
    private var focusCallback: (() -> Unit)? = null

    private val configListener: (OverlayRuntimeConfig) -> Unit = { cfg ->
        val next = OverlayThemes.resolve(cfg.theme)
        if (next.id != palette.id) {
            palette = next
            applyTheme()
        }
    }

    init {
        isFocusable = true
        isFocusableInTouchMode = true

        // Dimmed backdrop; tapping outside dismisses the card immediately.
        scrimView = View(context).apply {
            setBackgroundColor(palette.scrim)
            alpha = 0f
            setOnClickListener { dismissAnimated() }
        }
        addView(scrimView, LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.MATCH_PARENT))

        val dm = context.resources.displayMetrics
        val cardMaxW = minOf(dm.widthPixels - context.dp(28), context.dp(420))

        cardContainer = LinearLayout(context).apply {
            orientation = LinearLayout.VERTICAL
            elevation = context.dpF(14f)
            isClickable = true
            alpha = 0f
            scaleX = 0.94f
            scaleY = 0.94f
            translationY = context.dpF(14f)
        }

        // 1. Header bar: engine/mode badge + quick paste + close
        val header = LinearLayout(context).apply {
            orientation = LinearLayout.HORIZONTAL
            gravity = Gravity.CENTER_VERTICAL
            setPadding(context.dp(16), context.dp(12), context.dp(10), context.dp(8))
        }

        badgeText = TextView(context).apply {
            setTextSize(TypedValue.COMPLEX_UNIT_SP, 12f)
            typeface = Typeface.create(Typeface.SANS_SERIF, Typeface.BOLD)
            setPadding(context.dp(10), context.dp(4), context.dp(10), context.dp(4))
            text = "fast词典"
        }
        header.addView(badgeText, LinearLayout.LayoutParams(LayoutParams.WRAP_CONTENT, LayoutParams.WRAP_CONTENT))

        header.addView(View(context), LinearLayout.LayoutParams(0, 1, 1f))

        pasteBtn = makeHeaderAction("读取剪贴板").apply {
            visibility = if (showPasteAction) View.VISIBLE else View.GONE
            setOnClickListener {
                performHapticFeedback(HapticFeedbackConstants.KEYBOARD_TAP)
                val clip = onRequestReadClipboard?.invoke() ?: readClipboardDirect()
                if (!clip.isNullOrBlank()) {
                    startLookup(clip, forceOnline = false, rememberClip = true)
                } else {
                    showEmptyClipboardState()
                }
            }
        }
        header.addView(pasteBtn, LinearLayout.LayoutParams(LayoutParams.WRAP_CONTENT, context.dp(34)).apply {
            marginEnd = context.dp(4)
        })

        closeBtn = makeHeaderAction("✕").apply {
            minWidth = context.dp(34)
            setTextSize(TypedValue.COMPLEX_UNIT_SP, 15f)
            setOnClickListener { dismissAnimated() }
        }
        header.addView(closeBtn, LinearLayout.LayoutParams(context.dp(34), context.dp(34)))

        cardContainer.addView(header, LinearLayout.LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT))

        // 2. Original source snippet (collapsible for long paragraphs)
        sourceText = TextView(context).apply {
            setTextSize(TypedValue.COMPLEX_UNIT_SP, 13.5f)
            setLineSpacing(0f, 1.35f)
            maxLines = 3
            ellipsize = TextUtils.TruncateAt.END
            setPadding(context.dp(16), context.dp(2), context.dp(16), context.dp(11))
            setOnClickListener {
                sourceExpanded = !sourceExpanded
                maxLines = if (sourceExpanded) 40 else 3
                ellipsize = if (sourceExpanded) null else TextUtils.TruncateAt.END
            }
        }
        cardContainer.addView(sourceText, LinearLayout.LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT))

        sourceDivider = View(context)
        cardContainer.addView(sourceDivider, LinearLayout.LayoutParams(LayoutParams.MATCH_PARENT, context.dp(1).coerceAtLeast(1)))

        // 3. Scrollable translation / dictionary content body
        contentBody = LinearLayout(context).apply {
            orientation = LinearLayout.VERTICAL
            setPadding(context.dp(16), context.dp(14), context.dp(16), context.dp(14))
        }
        val maxScrollHeight = (dm.heightPixels * 0.44f).toInt().coerceAtLeast(context.dp(180))
        contentScroll = object : ScrollView(context) {
            override fun onMeasure(widthMeasureSpec: Int, heightMeasureSpec: Int) {
                val capped = MeasureSpec.makeMeasureSpec(maxScrollHeight, MeasureSpec.AT_MOST)
                super.onMeasure(widthMeasureSpec, capped)
            }
        }.apply {
            isVerticalScrollBarEnabled = true
            overScrollMode = View.OVER_SCROLL_IF_CONTENT_SCROLLS
            addView(contentBody, LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT))
        }
        cardContainer.addView(contentScroll, LinearLayout.LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT))

        // 4. Bottom minimal action bar
        actionDivider = View(context)
        cardContainer.addView(actionDivider, LinearLayout.LayoutParams(LayoutParams.MATCH_PARENT, context.dp(1).coerceAtLeast(1)))

        actionBar = LinearLayout(context).apply {
            orientation = LinearLayout.HORIZONTAL
            gravity = Gravity.CENTER_VERTICAL
            setPadding(context.dp(10), context.dp(8), context.dp(10), context.dp(10))
        }

        speakBtn = makeFooterButton("朗读") {
            val target = currentSource.trim()
            if (target.isNotEmpty()) {
                performHapticFeedback(HapticFeedbackConstants.KEYBOARD_TAP)
                OverlayBridge.speak(context, target, OverlayBridge.runtimeConfig.preferUS)
            }
        }
        copyBtn = makeFooterButton("复制译文") {
            val copy = currentResult?.copyText?.trim().orEmpty()
            if (copy.isNotEmpty()) {
                performHapticFeedback(HapticFeedbackConstants.KEYBOARD_TAP)
                writeClipboard(copy)
                copyBtn.text = "已复制"
                mainHandler.postDelayed({
                    if (!dismissed) copyBtn.text = "复制译文"
                }, 1300L)
            }
        }
        saveBtn = makeFooterButton("+ 生词本") {
            val res = currentResult ?: return@makeFooterButton
            val term = res.source.trim()
            if (term.isEmpty()) return@makeFooterButton
            performHapticFeedback(HapticFeedbackConstants.KEYBOARD_TAP)
            saveBtn.isEnabled = false
            OverlayBridge.toggleVocab(
                ctx = context,
                term = term,
                phonetic = res.phonetic,
                definition = res.definitionSummary,
            ) { ack ->
                if (dismissed) return@toggleVocab
                saveBtn.isEnabled = true
                currentResult = currentResult?.copy(saved = ack.saved)
                updateSaveButtonStyle(ack.saved)
            }
        }
        openBtn = makeFooterButton("主应用") {
            performHapticFeedback(HapticFeedbackConstants.KEYBOARD_TAP)
            val text = currentSource
            dismissAnimated()
            OverlayBridge.openInMainApp(context, text)
        }

        val btnLp = LinearLayout.LayoutParams(0, context.dp(38), 1f).apply {
            marginStart = context.dp(3)
            marginEnd = context.dp(3)
        }
        actionBar.addView(speakBtn, btnLp)
        actionBar.addView(copyBtn, LinearLayout.LayoutParams(btnLp))
        actionBar.addView(saveBtn, LinearLayout.LayoutParams(btnLp))
        actionBar.addView(openBtn, LinearLayout.LayoutParams(btnLp))

        cardContainer.addView(actionBar, LinearLayout.LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT))

        val cardLp = LayoutParams(cardMaxW, LayoutParams.WRAP_CONTENT, Gravity.CENTER).apply {
            bottomMargin = context.dp(24)
        }
        addView(cardContainer, cardLp)

        applyTheme()
        OverlayBridge.addConfigListener(configListener)
    }

    override fun onAttachedToWindow() {
        super.onAttachedToWindow()
        requestFocus()
        scrimView.animate().alpha(1f).setDuration(150L).start()
        cardContainer.animate()
            .alpha(1f)
            .scaleX(1f)
            .scaleY(1f)
            .translationY(0f)
            .setDuration(190L)
            .setInterpolator(DecelerateInterpolator(1.6f))
            .start()
    }

    override fun onDetachedFromWindow() {
        super.onDetachedFromWindow()
        if (currentReqId != 0L) {
            OverlayBridge.cancelLookup(currentReqId)
            currentReqId = 0L
        }
        OverlayBridge.removeConfigListener(configListener)
    }

    override fun onWindowFocusChanged(hasWindowFocus: Boolean) {
        super.onWindowFocusChanged(hasWindowFocus)
        if (hasWindowFocus) {
            val cb = focusCallback
            focusCallback = null
            cb?.invoke()
        }
    }

    fun runOnceFocused(action: () -> Unit) {
        if (hasWindowFocus()) {
            action()
            return
        }
        var ran = false
        val once = {
            if (!ran && !dismissed) {
                ran = true
                action()
            }
        }
        focusCallback = once
        // OEM safety net if window focus callback is delayed.
        mainHandler.postDelayed({ once() }, 160L)
    }

    override fun dispatchKeyEvent(event: KeyEvent): Boolean {
        if (event.keyCode == KeyEvent.KEYCODE_BACK && event.action == KeyEvent.ACTION_UP) {
            dismissAnimated()
            return true
        }
        return super.dispatchKeyEvent(event)
    }

    fun dismissAnimated() {
        if (dismissed) return
        dismissed = true
        OverlayBridge.stopSpeak()
        if (currentReqId != 0L) {
            OverlayBridge.cancelLookup(currentReqId)
            currentReqId = 0L
        }
        scrimView.animate().alpha(0f).setDuration(120L).start()
        cardContainer.animate()
            .alpha(0f)
            .scaleX(0.95f)
            .scaleY(0.95f)
            .translationY(context.dpF(10f))
            .setDuration(130L)
            .setListener(object : AnimatorListenerAdapter() {
                override fun onAnimationEnd(animation: Animator) {
                    onDismiss()
                }
            })
            .start()
    }

    fun showLoadingForText(rawText: String) {
        currentSource = rawText.trim()
        currentResult = null
        sourceExpanded = false
        sourceText.maxLines = 3
        sourceText.ellipsize = TextUtils.TruncateAt.END
        sourceText.visibility = if (currentSource.isNotEmpty()) View.VISIBLE else View.GONE
        sourceText.text = currentSource
        sourceDivider.visibility = sourceText.visibility

        badgeText.text = "极速翻译中…"
        copyBtn.isEnabled = false
        copyBtn.alpha = 0.45f
        saveBtn.visibility = View.GONE
        speakBtn.visibility = if (currentSource.isNotEmpty()) View.VISIBLE else View.GONE

        contentBody.removeAllViews()
        val row = LinearLayout(context).apply {
            orientation = LinearLayout.HORIZONTAL
            gravity = Gravity.CENTER_VERTICAL
            setPadding(0, context.dp(10), 0, context.dp(10))
        }
        val spinner = ProgressBar(context).apply {
            isIndeterminate = true
        }
        row.addView(spinner, LinearLayout.LayoutParams(context.dp(20), context.dp(20)).apply {
            marginEnd = context.dp(10)
        })
        val label = TextView(context).apply {
            text = "正在查询离线词典与国内直连引擎…"
            setTextSize(TypedValue.COMPLEX_UNIT_SP, 14f)
            setTextColor(palette.textMuted)
        }
        row.addView(label, LinearLayout.LayoutParams(LayoutParams.WRAP_CONTENT, LayoutParams.WRAP_CONTENT))
        contentBody.addView(row)
    }

    fun startLookup(text: String, forceOnline: Boolean = false, rememberClip: Boolean = false) {
        val cleaned = text.trim()
        if (cleaned.isEmpty()) {
            showEmptyClipboardState()
            return
        }
        if (currentReqId != 0L) {
            OverlayBridge.cancelLookup(currentReqId)
        }
        showLoadingForText(cleaned)
        val reqId = OverlayBridge.requestLookup(
            ctx = context,
            rawText = cleaned,
            forceOnline = forceOnline,
            rememberClip = rememberClip,
        ) { result ->
            if (dismissed || result.reqId != currentReqId) return@requestLookup
            renderResult(result)
        }
        currentReqId = reqId
    }

    fun showEmptyClipboardState() {
        currentSource = ""
        currentResult = null
        badgeText.text = "剪贴板翻译"
        sourceText.visibility = View.GONE
        sourceDivider.visibility = View.GONE
        speakBtn.visibility = View.GONE
        saveBtn.visibility = View.GONE
        copyBtn.isEnabled = false
        copyBtn.alpha = 0.45f

        contentBody.removeAllViews()
        val tip = TextView(context).apply {
            text = "未检测到新的剪贴板文字。可在任意 App 划词点「复制」后轻点悬浮球，或直接在下方输入翻译："
            setTextSize(TypedValue.COMPLEX_UNIT_SP, 13.5f)
            setLineSpacing(0f, 1.45f)
            setTextColor(palette.textSec)
        }
        contentBody.addView(tip, LinearLayout.LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT))

        val inputRow = LinearLayout(context).apply {
            orientation = LinearLayout.HORIZONTAL
            gravity = Gravity.CENTER_VERTICAL
            setPadding(0, context.dp(12), 0, context.dp(2))
        }
        val edit = EditText(context).apply {
            hint = "输入或粘贴英文/句子…"
            setHintTextColor(palette.textMuted)
            setTextColor(palette.text)
            setTextSize(TypedValue.COMPLEX_UNIT_SP, 14.5f)
            background = makeRoundedDrawable(context, palette.surfaceSubtle, 12f, palette.borderSubtle, 1f)
            setPadding(context.dp(12), context.dp(9), context.dp(12), context.dp(9))
            maxLines = 3
            imeOptions = EditorInfo.IME_ACTION_SEARCH
            isSingleLine = false
        }
        val goBtn = TextView(context).apply {
            text = "翻译"
            gravity = Gravity.CENTER
            setTextSize(TypedValue.COMPLEX_UNIT_SP, 13.5f)
            typeface = Typeface.create(Typeface.SANS_SERIF, Typeface.BOLD)
            setTextColor(palette.accentText)
            background = makeRipplePill(context, palette.accent, palette.surfacePress, 12f)
            setPadding(context.dp(16), context.dp(9), context.dp(16), context.dp(9))
            setOnClickListener {
                val q = edit.text?.toString()?.trim().orEmpty()
                if (q.isNotEmpty()) {
                    startLookup(q, forceOnline = false, rememberClip = false)
                }
            }
        }
        edit.setOnEditorActionListener { _, actionId, _ ->
            if (actionId == EditorInfo.IME_ACTION_SEARCH || actionId == EditorInfo.IME_ACTION_DONE) {
                val q = edit.text?.toString()?.trim().orEmpty()
                if (q.isNotEmpty()) startLookup(q, forceOnline = false, rememberClip = false)
                true
            } else {
                false
            }
        }
        inputRow.addView(edit, LinearLayout.LayoutParams(0, LayoutParams.WRAP_CONTENT, 1f).apply {
            marginEnd = context.dp(8)
        })
        inputRow.addView(goBtn, LinearLayout.LayoutParams(LayoutParams.WRAP_CONTENT, LayoutParams.WRAP_CONTENT))
        contentBody.addView(inputRow, LinearLayout.LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT))
    }

    private fun renderResult(res: OverlayLookupResult) {
        currentResult = res
        currentSource = res.source.ifBlank { currentSource }
        contentBody.removeAllViews()
        contentScroll.scrollTo(0, 0)

        // Build clean engine/latency badge
        val badgeParts = ArrayList<String>()
        if (res.engine.isNotBlank()) badgeParts.add(res.engine)
        if (res.offline) {
            badgeParts.add("秒出")
        } else if (res.elapsedMs > 0) {
            badgeParts.add("${res.elapsedMs}ms")
        }
        if (res.detectedLang.isNotBlank() && res.targetLang.isNotBlank() && res.mode == "translate") {
            badgeParts.add("${res.detectedLang} → ${res.targetLang}")
        }
        badgeText.text = if (badgeParts.isNotEmpty()) badgeParts.joinToString(" · ") else "fast词典"

        if (res.error.isNotBlank()) {
            sourceText.visibility = if (currentSource.isNotEmpty()) View.VISIBLE else View.GONE
            sourceText.text = currentSource
            sourceDivider.visibility = sourceText.visibility
            copyBtn.isEnabled = false
            copyBtn.alpha = 0.45f
            saveBtn.visibility = View.GONE

            val errView = TextView(context).apply {
                text = res.error
                setTextSize(TypedValue.COMPLEX_UNIT_SP, 14.5f)
                setLineSpacing(0f, 1.45f)
                setTextColor(palette.danger)
            }
            contentBody.addView(errView, LinearLayout.LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT))

            val retryBtn = TextView(context).apply {
                text = "重试翻译"
                gravity = Gravity.CENTER
                setTextSize(TypedValue.COMPLEX_UNIT_SP, 13.5f)
                typeface = Typeface.create(Typeface.SANS_SERIF, Typeface.BOLD)
                setTextColor(palette.accent)
                background = makeRipplePill(context, palette.accentSoft, palette.surfacePress, 10f)
                setPadding(context.dp(16), context.dp(9), context.dp(16), context.dp(9))
                setOnClickListener {
                    startLookup(currentSource, forceOnline = true, rememberClip = false)
                }
            }
            contentBody.addView(retryBtn, LinearLayout.LayoutParams(LayoutParams.WRAP_CONTENT, LayoutParams.WRAP_CONTENT).apply {
                topMargin = context.dp(12)
            })
            return
        }

        copyBtn.isEnabled = true
        copyBtn.alpha = 1f
        copyBtn.text = "复制译文"
        speakBtn.visibility = if (currentSource.isNotEmpty()) View.VISIBLE else View.GONE

        if (res.mode == "word") {
            // In word mode the headword is already showcased cleanly inside the body.
            sourceText.visibility = View.GONE
            sourceDivider.visibility = View.GONE
            saveBtn.visibility = View.VISIBLE
            updateSaveButtonStyle(res.saved)

            val headRow = LinearLayout(context).apply {
                orientation = LinearLayout.HORIZONTAL
                gravity = Gravity.CENTER_VERTICAL
            }
            val headword = TextView(context).apply {
                text = res.source
                setTextSize(TypedValue.COMPLEX_UNIT_SP, 25f)
                typeface = Typeface.create(Typeface.SERIF, Typeface.BOLD)
                setTextColor(palette.text)
                setTextIsSelectable(true)
            }
            headRow.addView(headword, LinearLayout.LayoutParams(0, LayoutParams.WRAP_CONTENT, 1f))
            if (res.tag.isNotBlank()) {
                val tagPill = TextView(context).apply {
                    text = res.tag
                    setTextSize(TypedValue.COMPLEX_UNIT_SP, 11.5f)
                    setTextColor(palette.accent)
                    background = makeRoundedDrawable(context, palette.accentSoft, 10f)
                    setPadding(context.dp(8), context.dp(3), context.dp(8), context.dp(3))
                }
                headRow.addView(tagPill, LinearLayout.LayoutParams(LayoutParams.WRAP_CONTENT, LayoutParams.WRAP_CONTENT).apply {
                    marginStart = context.dp(8)
                })
            }
            contentBody.addView(headRow, LinearLayout.LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT))

            // Phonetic + US/UK pronunciation row
            val phonRow = LinearLayout(context).apply {
                orientation = LinearLayout.HORIZONTAL
                gravity = Gravity.CENTER_VERTICAL
                setPadding(0, context.dp(6), 0, context.dp(10))
            }
            if (res.phonetic.isNotBlank()) {
                val phonView = TextView(context).apply {
                    text = res.phonetic
                    setTextSize(TypedValue.COMPLEX_UNIT_SP, 13.5f)
                    setTextColor(palette.textMuted)
                }
                phonRow.addView(phonView, LinearLayout.LayoutParams(LayoutParams.WRAP_CONTENT, LayoutParams.WRAP_CONTENT).apply {
                    marginEnd = context.dp(10)
                })
            }
            phonRow.addView(makeSmallPill("美音") {
                performHapticFeedback(HapticFeedbackConstants.KEYBOARD_TAP)
                OverlayBridge.speak(context, res.source, true)
            }, LinearLayout.LayoutParams(LayoutParams.WRAP_CONTENT, LayoutParams.WRAP_CONTENT).apply {
                marginEnd = context.dp(6)
            })
            phonRow.addView(makeSmallPill("英音") {
                performHapticFeedback(HapticFeedbackConstants.KEYBOARD_TAP)
                OverlayBridge.speak(context, res.source, false)
            })
            contentBody.addView(phonRow, LinearLayout.LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT))

            // Explains list
            for ((idx, line) in res.explains.withIndex()) {
                val tv = TextView(context).apply {
                    text = line
                    setTextSize(TypedValue.COMPLEX_UNIT_SP, 15.5f)
                    setLineSpacing(0f, 1.48f)
                    setTextColor(palette.text)
                    setTextIsSelectable(true)
                }
                contentBody.addView(tv, LinearLayout.LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT).apply {
                    if (idx > 0) topMargin = context.dp(5)
                })
            }

            if (res.exchange.isNotBlank()) {
                val exView = TextView(context).apply {
                    text = "词形变化：${res.exchange}"
                    setTextSize(TypedValue.COMPLEX_UNIT_SP, 12.5f)
                    setLineSpacing(0f, 1.4f)
                    setTextColor(palette.textMuted)
                }
                contentBody.addView(exView, LinearLayout.LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT).apply {
                    topMargin = context.dp(10)
                })
            }

            if (res.offline) {
                val moreBtn = makeSmallPill("联网查详释") {
                    startLookup(res.source, forceOnline = true, rememberClip = false)
                }
                contentBody.addView(moreBtn, LinearLayout.LayoutParams(LayoutParams.WRAP_CONTENT, LayoutParams.WRAP_CONTENT).apply {
                    topMargin = context.dp(12)
                })
            }
        } else {
            // Sentence / paragraph translation mode: original snippet above, clear translation below.
            sourceText.visibility = View.VISIBLE
            sourceText.text = res.source
            sourceDivider.visibility = View.VISIBLE

            // Allow saving concise phrases (<= 40 chars), hide bookmark for full paragraphs.
            val canSave = res.source.length <= 40 && !res.source.contains('\n')
            saveBtn.visibility = if (canSave) View.VISIBLE else View.GONE
            if (canSave) updateSaveButtonStyle(res.saved)

            val transView = TextView(context).apply {
                text = res.translation
                setTextSize(TypedValue.COMPLEX_UNIT_SP, 16.5f)
                setLineSpacing(0f, 1.55f)
                setTextColor(palette.text)
                setTextIsSelectable(true)
            }
            contentBody.addView(transView, LinearLayout.LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT))
        }
    }

    private fun makeHeaderAction(label: String): TextView = TextView(context).apply {
        text = label
        gravity = Gravity.CENTER
        setTextSize(TypedValue.COMPLEX_UNIT_SP, 12.5f)
        setPadding(context.dp(10), context.dp(4), context.dp(10), context.dp(4))
    }

    private fun makeSmallPill(label: String, onClick: () -> Unit): TextView = TextView(context).apply {
        text = label
        gravity = Gravity.CENTER
        setTextSize(TypedValue.COMPLEX_UNIT_SP, 12f)
        setTextColor(palette.textSec)
        background = makeRipplePill(context, palette.surfaceSubtle, palette.surfacePress, 12f)
        setPadding(context.dp(10), context.dp(5), context.dp(10), context.dp(5))
        setOnClickListener { onClick() }
    }

    private fun makeFooterButton(label: String, onClick: () -> Unit): TextView = TextView(context).apply {
        text = label
        gravity = Gravity.CENTER
        setTextSize(TypedValue.COMPLEX_UNIT_SP, 13f)
        typeface = Typeface.create(Typeface.SANS_SERIF, Typeface.NORMAL)
        maxLines = 1
        ellipsize = TextUtils.TruncateAt.END
        setOnClickListener { onClick() }
    }

    private fun updateSaveButtonStyle(saved: Boolean) {
        if (saved) {
            saveBtn.text = "已收藏"
            saveBtn.setTextColor(palette.accent)
            saveBtn.background = makeRipplePill(context, palette.accentSoft, palette.surfacePress, 10f)
        } else {
            saveBtn.text = "+ 生词本"
            saveBtn.setTextColor(palette.textSec)
            saveBtn.background = makeRipplePill(context, palette.surfaceSubtle, palette.surfacePress, 10f)
        }
    }

    private fun applyTheme() {
        scrimView.setBackgroundColor(palette.scrim)
        cardContainer.background = makeRoundedDrawable(context, palette.surface, 20f, palette.borderSubtle, 1f)

        badgeText.setTextColor(palette.accent)
        badgeText.background = makeRoundedDrawable(context, palette.accentSoft, 12f)

        pasteBtn.setTextColor(palette.accent)
        pasteBtn.background = makeRipplePill(context, palette.surfaceSubtle, palette.surfacePress, 12f)

        closeBtn.setTextColor(palette.textMuted)
        closeBtn.background = makeRipplePill(context, Color.TRANSPARENT, palette.surfacePress, 17f)

        sourceText.setTextColor(palette.textSec)
        sourceDivider.setBackgroundColor(palette.hairline)
        actionDivider.setBackgroundColor(palette.hairline)

        speakBtn.setTextColor(palette.textSec)
        speakBtn.background = makeRipplePill(context, palette.surfaceSubtle, palette.surfacePress, 10f)

        copyBtn.setTextColor(palette.text)
        copyBtn.background = makeRipplePill(context, palette.surfaceSubtle, palette.surfacePress, 10f)

        openBtn.setTextColor(palette.accent)
        openBtn.background = makeRipplePill(context, palette.accentSoft, palette.surfacePress, 10f)

        updateSaveButtonStyle(currentResult?.saved == true)
    }

    private fun readClipboardDirect(): String? {
        val cm = context.getSystemService(Context.CLIPBOARD_SERVICE) as? ClipboardManager ?: return null
        val clip = cm.primaryClip ?: return null
        if (clip.itemCount <= 0) return null
        return clip.getItemAt(0).coerceToText(context)?.toString()?.trim()?.takeIf { it.isNotEmpty() }
    }

    private fun writeClipboard(text: String) {
        val cm = context.getSystemService(Context.CLIPBOARD_SERVICE) as? ClipboardManager ?: return
        cm.setPrimaryClip(ClipData.newPlainText("fastDictionary", text))
    }
}
