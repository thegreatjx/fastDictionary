package dev.mygo

import android.animation.Animator
import android.animation.AnimatorListenerAdapter
import android.content.ClipData
import android.content.ClipboardManager
import android.content.Context
import android.content.res.ColorStateList
import android.graphics.Point
import android.graphics.Rect
import android.graphics.Typeface
import android.os.Build
import android.os.Handler
import android.os.Looper
import android.text.TextUtils
import android.util.TypedValue
import android.view.Gravity
import android.view.HapticFeedbackConstants
import android.view.KeyEvent
import android.view.View
import android.view.ViewGroup
import android.view.ViewTreeObserver
import android.view.WindowInsets
import android.view.WindowManager
import android.view.animation.DecelerateInterpolator
import android.view.inputmethod.EditorInfo
import android.widget.EditText
import android.widget.FrameLayout
import android.widget.ImageView
import android.widget.LinearLayout
import android.widget.ProgressBar
import android.widget.ScrollView
import android.widget.TextView

internal class OverlayCardView(
    context: Context,
    private val showPasteAction: Boolean,
    private val onRequestReadClipboard: (() -> String?)? = null,
    private val onDismiss: () -> Unit,
) : FrameLayout(context) {

    private val mainHandler = Handler(Looper.getMainLooper())
    private var palette: OverlayPalette = OverlayBridge.loadPersistedConfig(context).palette

    private val scrimView: View
    private val cardContainer: LinearLayout
    private val badgeText: TextView
    private val closeBtn: ImageView
    private val sourceText: TextView
    private val sourceDivider: View
    private val contentScroll: ScrollView
    private val contentBody: LinearLayout
    private val actionDivider: View
    private val actionBar: LinearLayout
    private val statusNotice: TextView

    private val speakBtn: FooterButton
    private val copyBtn: FooterButton
    private val saveBtn: FooterButton
    private val openBtn: FooterButton

    private var activeInput: EditText? = null
    private var currentReqId: Long = 0L
    private var currentVocabReqId: Long = 0L
    private var currentSource: String = ""
    private var currentResult: OverlayLookupResult? = null
    private var sourceExpanded: Boolean = false
    private var dismissed: Boolean = false
    private var focusCallback: (() -> Unit)? = null
    private var lastImeHeightPx: Int = 0
    private var statusBarInsetPx: Int = 0
    private var lastNavInsetPx: Int = 0
    private var maxCardHeightPx: Int = 0

    private val posPrefixes = listOf(
        "prep.", "conj.", "pron.", "adj.", "adv.", "num.", "art.", "aux.", "int.",
        "vt.", "vi.", "n.", "v.", "a.", "s.", "r.", "u.",
    )

    private val configListener: (OverlayRuntimeConfig) -> Unit = { cfg ->
        palette = cfg.palette
        applyTheme()
        val res = currentResult
        if (res != null && activeInput == null && !dismissed) {
            renderResult(res)
        }
    }

    private val globalLayoutListener = ViewTreeObserver.OnGlobalLayoutListener {
        if (dismissed || Build.VERSION.SDK_INT >= Build.VERSION_CODES.R) return@OnGlobalLayoutListener
        val rect = Rect()
        getWindowVisibleDisplayFrame(rect)
        val totalH = screenHeightPx()
        val navInset = navBarInsetEstimate()
        val keypadH = (totalH - rect.bottom).coerceAtLeast(0)
        val imeH = if (keypadH > totalH * 0.15f) keypadH else 0
        if (imeH != lastImeHeightPx) {
            lastImeHeightPx = imeH
            updateCardConstraints(imeH, navInset)
            if (imeH > 0) scrollActiveInputIntoView()
        }
    }

    init {
        isFocusable = true
        isFocusableInTouchMode = true
        disableDefaultFocusHighlight()
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.R) {
            setOnApplyWindowInsetsListener { _, insets ->
                if (!dismissed) {
                    statusBarInsetPx = insets.getInsets(WindowInsets.Type.statusBars()).top
                    val navBottom = insets.getInsets(WindowInsets.Type.navigationBars()).bottom
                    val imeBottom = insets.getInsets(WindowInsets.Type.ime()).bottom
                    val navChanged = imeBottom == 0 && navBottom != lastNavInsetPx
                    lastNavInsetPx = navBottom
                    if (imeBottom != lastImeHeightPx || navChanged) {
                        lastImeHeightPx = imeBottom
                        updateCardConstraints(imeBottom, navBottom)
                        if (imeBottom > 0) scrollActiveInputIntoView()
                    }
                }
                insets
            }
        }

        val dm = context.resources.displayMetrics
        val cardMaxW = minOf(dm.widthPixels - context.dp(32), context.dp(400))
        maxCardHeightPx = (dm.heightPixels * 0.78f).toInt().coerceAtLeast(context.dp(240))

        scrimView = View(context).apply {
            alpha = 0f
            disableDefaultFocusHighlight()
            setOnClickListener { dismissAnimated() }
        }
        addView(scrimView, LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.MATCH_PARENT))

        cardContainer = object : LinearLayout(context) {
            override fun onMeasure(widthMeasureSpec: Int, heightMeasureSpec: Int) {
                val cappedH = MeasureSpec.makeMeasureSpec(maxCardHeightPx, MeasureSpec.AT_MOST)
                super.onMeasure(widthMeasureSpec, cappedH)
            }
        }.apply {
            orientation = LinearLayout.VERTICAL
            elevation = context.dpF(12f)
            isClickable = true
            isFocusable = true
            disableDefaultFocusHighlight()
            alpha = 0f
            scaleX = 0.96f
            scaleY = 0.96f
            translationY = context.dpF(12f)
        }

        // 1. Header bar: engine/mode subtle label (12sp/400) + close button (48x48dp)
        val header = LinearLayout(context).apply {
            orientation = LinearLayout.HORIZONTAL
            gravity = Gravity.CENTER_VERTICAL
            minimumHeight = context.dp(OverlayTokens.TOUCH_TARGET_DP)
            setPadding(context.dp(16), context.dp(4), context.dp(4), context.dp(4))
        }

        badgeText = TextView(context).apply {
            setTextSize(TypedValue.COMPLEX_UNIT_SP, OverlayTokens.FONT_MICRO_SP)
            typeface = Typeface.create(Typeface.SANS_SERIF, Typeface.NORMAL)
            maxLines = 1
            ellipsize = TextUtils.TruncateAt.END
            text = "fast词典"
        }
        header.addView(badgeText, LinearLayout.LayoutParams(0, LayoutParams.WRAP_CONTENT, 1f))

        closeBtn = ImageView(context).apply {
            setImageDrawable(phosphorDrawable(context, PhosphorPaths.CLOSE, palette.textSec, 20))
            scaleType = ImageView.ScaleType.CENTER
            contentDescription = "关闭翻译卡片"
            disableDefaultFocusHighlight()
            setOnClickListener { dismissAnimated() }
        }
        val touchPx = context.dp(OverlayTokens.TOUCH_TARGET_DP)
        header.addView(closeBtn, LinearLayout.LayoutParams(touchPx, touchPx))

        cardContainer.addView(header, LinearLayout.LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT))

        // 2. Original source snippet (collapsible, minHeight 44dp)
        sourceText = TextView(context).apply {
            setTextSize(TypedValue.COMPLEX_UNIT_SP, OverlayTokens.FONT_CONTROL_SP)
            typeface = Typeface.create(Typeface.SANS_SERIF, Typeface.NORMAL)
            setLineSpacing(0f, 1.4f)
            maxLines = 3
            minimumHeight = context.dp(OverlayTokens.TOUCH_TARGET_DP)
            disableDefaultFocusHighlight()
            gravity = Gravity.CENTER_VERTICAL
            ellipsize = TextUtils.TruncateAt.END
            setPadding(context.dp(16), context.dp(6), context.dp(16), context.dp(10))
            setOnClickListener {
                sourceExpanded = !sourceExpanded
                maxLines = if (sourceExpanded) 40 else 3
                ellipsize = if (sourceExpanded) null else TextUtils.TruncateAt.END
            }
        }
        cardContainer.addView(sourceText, LinearLayout.LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT))

        sourceDivider = View(context)
        cardContainer.addView(sourceDivider, LinearLayout.LayoutParams(LayoutParams.MATCH_PARENT, context.dp(1).coerceAtLeast(1)))

        // 3. Scrollable content body (weight 1 so footer stays pinned outside ScrollView)
        contentBody = LinearLayout(context).apply {
            orientation = LinearLayout.VERTICAL
            setPadding(context.dp(16), context.dp(14), context.dp(16), context.dp(14))
        }
        contentScroll = ScrollView(context).apply {
            isVerticalScrollBarEnabled = true
            overScrollMode = View.OVER_SCROLL_IF_CONTENT_SCROLLS
            addView(contentBody, LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT))
        }
        cardContainer.addView(contentScroll, LinearLayout.LayoutParams(LayoutParams.MATCH_PARENT, 0, 1f))

        // Optional inline status notice (e.g. vocab save failure / TTS unavailable)
        statusNotice = TextView(context).apply {
            visibility = View.GONE
            setTextSize(TypedValue.COMPLEX_UNIT_SP, OverlayTokens.FONT_HELPER_SP)
            typeface = Typeface.create(Typeface.SANS_SERIF, Typeface.NORMAL)
            setPadding(context.dp(16), context.dp(6), context.dp(16), context.dp(6))
        }
        cardContainer.addView(statusNotice, LinearLayout.LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT))

        // 4. Fixed bottom action bar (height >= 56dp, every button >= 48dp)
        actionDivider = View(context)
        cardContainer.addView(actionDivider, LinearLayout.LayoutParams(LayoutParams.MATCH_PARENT, context.dp(1).coerceAtLeast(1)))

        actionBar = LinearLayout(context).apply {
            orientation = LinearLayout.HORIZONTAL
            gravity = Gravity.CENTER_VERTICAL
            minimumHeight = context.dp(56)
            setPadding(context.dp(8), context.dp(4), context.dp(8), context.dp(4))
        }

        speakBtn = makeFooterButton("朗读", "朗读原文", PhosphorPaths.SPEAK) {
            val target = currentSource.trim()
            if (target.isNotEmpty()) {
                performHapticFeedback(HapticFeedbackConstants.KEYBOARD_TAP)
                val langHint = currentResult?.detectedLang.orEmpty()
                speakBtn.text = "朗读中"
                OverlayBridge.speak(
                    ctx = context,
                    rawText = target,
                    us = OverlayBridge.runtimeConfig.preferUS,
                    langHint = langHint,
                ) { ok ->
                    if (dismissed) return@speak
                    if (!ok) {
                        showInlineNotice("当前语言语音暂不可用", isError = true)
                    }
                    mainHandler.postDelayed({
                        if (!dismissed) speakBtn.text = "朗读"
                    }, 900L)
                }
            }
        }
        copyBtn = makeFooterButton("复制", "复制译文", PhosphorPaths.COPY) {
            val copy = currentResult?.copyText?.trim().orEmpty()
            if (copy.isNotEmpty()) {
                performHapticFeedback(HapticFeedbackConstants.KEYBOARD_TAP)
                writeClipboard(copy)
                copyBtn.text = "已复制"
                styleCopyButton(palette.success)
                mainHandler.postDelayed({
                    if (!dismissed) {
                        copyBtn.text = "复制"
                        styleCopyButton(palette.text)
                    }
                }, 2000L)
            }
        }
        saveBtn = makeFooterButton("生词本", "加入或移出生词本", PhosphorPaths.BOOKMARK) {
            val res = currentResult ?: return@makeFooterButton
            val term = res.source.trim()
            if (term.isEmpty()) return@makeFooterButton
            performHapticFeedback(HapticFeedbackConstants.KEYBOARD_TAP)
            saveBtn.isEnabled = false
            saveBtn.text = "保存中…"
            if (currentVocabReqId != 0L) {
                OverlayBridge.cancelVocab(currentVocabReqId)
            }
            currentVocabReqId = OverlayBridge.toggleVocab(
                ctx = context,
                term = term,
                phonetic = res.phonetic,
                definition = res.definitionSummary,
            ) { ack ->
                if (dismissed) return@toggleVocab
                currentVocabReqId = 0L
                saveBtn.isEnabled = true
                if (ack.error.isNotBlank()) {
                    updateSaveButtonStyle(currentResult?.saved == true)
                    showInlineNotice(ack.error, isError = true)
                    return@toggleVocab
                }
                currentResult = currentResult?.copy(saved = ack.saved)
                updateSaveButtonStyle(ack.saved)
                if (ack.message.isNotBlank()) {
                    showInlineNotice(ack.message, isError = false)
                }
            }
        }
        openBtn = makeFooterButton("主应用", "在主应用中打开") {
            performHapticFeedback(HapticFeedbackConstants.KEYBOARD_TAP)
            val text = currentSource
            dismissAnimated()
            OverlayBridge.openInMainApp(context, text)
        }

        val btnLp = LinearLayout.LayoutParams(0, touchPx, 1f).apply {
            marginStart = context.dp(2)
            marginEnd = context.dp(2)
        }
        actionBar.addView(speakBtn, btnLp)
        actionBar.addView(copyBtn, LinearLayout.LayoutParams(btnLp))
        actionBar.addView(saveBtn, LinearLayout.LayoutParams(btnLp))
        actionBar.addView(openBtn, LinearLayout.LayoutParams(btnLp))

        cardContainer.addView(actionBar, LinearLayout.LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT))

        val cardLp = LayoutParams(cardMaxW, LayoutParams.WRAP_CONTENT, Gravity.CENTER).apply {
            bottomMargin = navBarInsetEstimate() + context.dp(16)
            topMargin = context.dp(24)
        }
        addView(cardContainer, cardLp)

        applyTheme()
        OverlayBridge.addConfigListener(configListener)
    }

    private fun navBarInsetEstimate(): Int {
        val resId = context.resources.getIdentifier("navigation_bar_height", "dimen", "android")
        return if (resId > 0) context.resources.getDimensionPixelSize(resId) else context.dp(24)
    }

    private fun screenHeightPx(): Int {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.R) {
            val wm = context.getSystemService(Context.WINDOW_SERVICE) as WindowManager
            return wm.currentWindowMetrics.bounds.height()
        }
        val wm = context.getSystemService(Context.WINDOW_SERVICE) as WindowManager
        val pt = Point()
        @Suppress("DEPRECATION")
        wm.defaultDisplay.getRealSize(pt)
        return if (pt.y > 0) pt.y else resources.displayMetrics.heightPixels
    }

    private fun updateCardConstraints(imeH: Int, navInset: Int) {
        val screenH = screenHeightPx().takeIf { it > 0 } ?: resources.displayMetrics.heightPixels
        val statusTop = if (statusBarInsetPx > 0) statusBarInsetPx else context.dp(24)
        val avail = (screenH - imeH - statusTop - context.dp(20)).coerceAtLeast(context.dp(160))
        maxCardHeightPx = minOf((screenH * 0.78f).toInt(), avail)
        val lp = cardContainer.layoutParams as? LayoutParams ?: return
        if (imeH > 0) {
            lp.gravity = Gravity.BOTTOM or Gravity.CENTER_HORIZONTAL
            lp.bottomMargin = imeH + context.dp(8)
            lp.topMargin = 0
        } else {
            lp.gravity = Gravity.CENTER
            lp.bottomMargin = (if (lastNavInsetPx > 0) lastNavInsetPx else navInset) + context.dp(16)
            lp.topMargin = context.dp(24)
        }
        cardContainer.layoutParams = lp
        cardContainer.requestLayout()
    }

    private fun scrollActiveInputIntoView() {
        contentScroll.post {
            activeInput?.let { et ->
                contentScroll.smoothScrollTo(0, et.bottom)
            }
        }
    }

    override fun onAttachedToWindow() {
        super.onAttachedToWindow()
        disableDefaultFocusHighlight()
        requestFocus()
        requestApplyInsets()
        viewTreeObserver.addOnGlobalLayoutListener(globalLayoutListener)
        scrimView.animate().alpha(1f).setDuration(140L).start()
        cardContainer.animate()
            .alpha(1f)
            .scaleX(1f)
            .scaleY(1f)
            .translationY(0f)
            .setDuration(170L)
            .setInterpolator(DecelerateInterpolator(1.5f))
            .start()
    }

    override fun onDetachedFromWindow() {
        super.onDetachedFromWindow()
        viewTreeObserver.removeOnGlobalLayoutListener(globalLayoutListener)
        mainHandler.removeCallbacksAndMessages(null)
        if (currentReqId != 0L) {
            OverlayBridge.cancelLookup(currentReqId)
            currentReqId = 0L
        }
        if (currentVocabReqId != 0L) {
            OverlayBridge.cancelVocab(currentVocabReqId)
            currentVocabReqId = 0L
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
        if (currentVocabReqId != 0L) {
            OverlayBridge.cancelVocab(currentVocabReqId)
            currentVocabReqId = 0L
        }
        scrimView.animate().alpha(0f).setDuration(120L).start()
        cardContainer.animate()
            .alpha(0f)
            .scaleX(0.96f)
            .scaleY(0.96f)
            .translationY(context.dpF(10f))
            .setDuration(130L)
            .setListener(object : AnimatorListenerAdapter() {
                override fun onAnimationEnd(animation: Animator) {
                    onDismiss()
                }
            })
            .start()
    }

    private fun showInlineNotice(msg: String, isError: Boolean) {
        statusNotice.text = msg
        statusNotice.setTextColor(if (isError) palette.danger else palette.success)
        statusNotice.visibility = View.VISIBLE
        if (!isError) {
            mainHandler.postDelayed({
                if (!dismissed) statusNotice.visibility = View.GONE
            }, 2000L)
        }
    }

    fun showLoadingForText(rawText: String) {
        activeInput = null
        statusNotice.visibility = View.GONE
        currentSource = rawText.trim()
        currentResult = null
        sourceExpanded = false
        sourceText.maxLines = 2
        sourceText.ellipsize = TextUtils.TruncateAt.END
        sourceText.visibility = if (currentSource.isNotEmpty()) View.VISIBLE else View.GONE
        sourceText.text = currentSource
        sourceDivider.visibility = sourceText.visibility

        badgeText.text = "翻译中…"
        copyBtn.isEnabled = false
        styleCopyButton(palette.textMuted)
        saveBtn.visibility = View.GONE
        speakBtn.visibility = if (currentSource.isNotEmpty()) View.VISIBLE else View.GONE

        contentBody.removeAllViews()
        val row = LinearLayout(context).apply {
            orientation = LinearLayout.HORIZONTAL
            gravity = Gravity.CENTER_VERTICAL
            setPadding(0, context.dp(8), 0, context.dp(8))
        }
        val spinner = ProgressBar(context).apply {
            isIndeterminate = true
            indeterminateTintList = ColorStateList.valueOf(palette.accent)
        }
        row.addView(spinner, LinearLayout.LayoutParams(context.dp(20), context.dp(20)).apply {
            marginEnd = context.dp(10)
        })
        val label = TextView(context).apply {
            text = "正在翻译…"
            setTextSize(TypedValue.COMPLEX_UNIT_SP, OverlayTokens.FONT_BODY_SP)
            typeface = Typeface.create(Typeface.SANS_SERIF, Typeface.NORMAL)
            setTextColor(palette.textSec)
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
        statusNotice.visibility = View.GONE
        badgeText.text = "剪贴板翻译"
        sourceText.visibility = View.GONE
        sourceDivider.visibility = View.GONE
        speakBtn.visibility = View.GONE
        saveBtn.visibility = View.GONE
        copyBtn.isEnabled = false
        styleCopyButton(palette.textMuted)

        contentBody.removeAllViews()
        val tip = TextView(context).apply {
            text = "剪贴板为空，复制英文后回来即可翻译，或在下方手动输入："
            setTextSize(TypedValue.COMPLEX_UNIT_SP, OverlayTokens.FONT_BODY_SP)
            typeface = Typeface.create(Typeface.SANS_SERIF, Typeface.NORMAL)
            setLineSpacing(0f, 1.5f)
            setTextColor(palette.textSec)
        }
        contentBody.addView(tip, LinearLayout.LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT))

        val edit = EditText(context).apply {
            hint = "输入英文单词或句子…"
            setHintTextColor(palette.textMuted)
            setTextColor(palette.text)
            setTextSize(TypedValue.COMPLEX_UNIT_SP, OverlayTokens.FONT_BODY_SP)
            typeface = Typeface.create(Typeface.SANS_SERIF, Typeface.NORMAL)
            background = makeRoundedDrawable(context, palette.surfaceSubtle, OverlayTokens.RADIUS_SM_DP, palette.borderCtrl, 1f)
            setPadding(context.dp(12), context.dp(10), context.dp(12), context.dp(10))
            minimumHeight = context.dp(OverlayTokens.TOUCH_TARGET_DP)
            maxLines = 4
            imeOptions = EditorInfo.IME_ACTION_SEARCH
            isSingleLine = false
            disableDefaultFocusHighlight()
        }
        activeInput = edit
        contentBody.addView(edit, LinearLayout.LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT).apply {
            topMargin = context.dp(12)
        })

        val btnRow = LinearLayout(context).apply {
            orientation = LinearLayout.HORIZONTAL
            gravity = Gravity.CENTER_VERTICAL
        }
        val touchPx = context.dp(OverlayTokens.TOUCH_TARGET_DP)

        if (showPasteAction) {
            val pasteAndGo = TextView(context).apply {
                text = "粘贴并翻译"
                gravity = Gravity.CENTER
                contentDescription = "粘贴剪贴板并翻译"
                setTextSize(TypedValue.COMPLEX_UNIT_SP, OverlayTokens.FONT_CONTROL_SP)
                typeface = Typeface.create(Typeface.SANS_SERIF, Typeface.NORMAL)
                setTextColor(palette.text)
                background = makeRipplePill(context, palette.surface, palette.surfacePress, OverlayTokens.RADIUS_SM_DP, palette.borderCtrl, 1f)
                setOnClickListener {
                    val clip = onRequestReadClipboard?.invoke() ?: readClipboardDirect()
                    if (!clip.isNullOrBlank()) {
                        startLookup(clip, forceOnline = false, rememberClip = true)
                    } else {
                        showInlineNotice("剪贴板仍为空", isError = true)
                    }
                }
            }
            btnRow.addView(pasteAndGo, LinearLayout.LayoutParams(0, touchPx, 1f).apply {
                marginEnd = context.dp(8)
            })
        }

        val goBtn = TextView(context).apply {
            text = "翻译"
            gravity = Gravity.CENTER
            contentDescription = "开始翻译"
            setTextSize(TypedValue.COMPLEX_UNIT_SP, OverlayTokens.FONT_CONTROL_SP)
            typeface = Typeface.create(Typeface.SANS_SERIF, Typeface.NORMAL)
            setTextColor(palette.accentText)
            background = makeRipplePill(context, palette.accent, palette.accentPress, OverlayTokens.RADIUS_SM_DP)
            setOnClickListener {
                val q = edit.text?.toString()?.trim().orEmpty()
                if (q.isNotEmpty()) {
                    startLookup(q, forceOnline = false, rememberClip = false)
                } else {
                    showInlineNotice("请先输入需要翻译的内容", isError = true)
                }
            }
        }
        btnRow.addView(goBtn, LinearLayout.LayoutParams(0, touchPx, 1f))

        edit.setOnEditorActionListener { _, actionId, _ ->
            if (actionId == EditorInfo.IME_ACTION_SEARCH || actionId == EditorInfo.IME_ACTION_DONE) {
                val q = edit.text?.toString()?.trim().orEmpty()
                if (q.isNotEmpty()) startLookup(q, forceOnline = false, rememberClip = false)
                true
            } else {
                false
            }
        }

        contentBody.addView(btnRow, LinearLayout.LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT).apply {
            topMargin = context.dp(12)
        })
    }

    private fun renderResult(res: OverlayLookupResult) {
        activeInput = null
        statusNotice.visibility = View.GONE
        currentResult = res
        currentSource = res.source.ifBlank { currentSource }
        contentBody.removeAllViews()
        contentScroll.scrollTo(0, 0)

        val badgeParts = ArrayList<String>()
        if (res.engine.isNotBlank()) badgeParts.add(res.engine)
        if (res.offline) {
            badgeParts.add("本地")
        } else if (res.elapsedMs > 0) {
            badgeParts.add("${res.elapsedMs}ms")
        }
        if (res.detectedLang.isNotBlank() && res.targetLang.isNotBlank() && res.mode == "translate") {
            badgeParts.add("${res.detectedLang} → ${res.targetLang}")
        }
        badgeText.text = if (badgeParts.isNotEmpty()) badgeParts.joinToString(" · ") else "fast词典"

        if (res.error.isNotBlank()) {
            sourceText.maxLines = 3
            sourceText.visibility = if (currentSource.isNotEmpty()) View.VISIBLE else View.GONE
            sourceText.text = currentSource
            sourceDivider.visibility = sourceText.visibility
            copyBtn.isEnabled = false
            styleCopyButton(palette.textMuted)
            saveBtn.visibility = View.GONE

            val errView = TextView(context).apply {
                text = res.error
                setTextSize(TypedValue.COMPLEX_UNIT_SP, OverlayTokens.FONT_BODY_SP)
                typeface = Typeface.create(Typeface.SANS_SERIF, Typeface.NORMAL)
                setLineSpacing(0f, 1.5f)
                setTextColor(palette.danger)
            }
            contentBody.addView(errView, LinearLayout.LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT))

            val retryBtn = TextView(context).apply {
                text = "重试翻译"
                gravity = Gravity.CENTER
                disableDefaultFocusHighlight()
                contentDescription = "重试翻译"
                setTextSize(TypedValue.COMPLEX_UNIT_SP, OverlayTokens.FONT_CONTROL_SP)
                typeface = Typeface.create(Typeface.SANS_SERIF, Typeface.NORMAL)
                setTextColor(palette.accentText)
                background = makeRipplePill(context, palette.accent, palette.accentPress, OverlayTokens.RADIUS_SM_DP)
                setOnClickListener {
                    startLookup(currentSource, forceOnline = true, rememberClip = false)
                }
            }
            contentBody.addView(
                retryBtn,
                LinearLayout.LayoutParams(LayoutParams.MATCH_PARENT, context.dp(OverlayTokens.TOUCH_TARGET_DP)).apply {
                    topMargin = context.dp(12)
                },
            )
            return
        }

        copyBtn.isEnabled = true
        styleCopyButton(palette.text)
        copyBtn.text = "复制"
        speakBtn.visibility = if (currentSource.isNotEmpty()) View.VISIBLE else View.GONE

        if (res.mode == "word") {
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
                setTextSize(TypedValue.COMPLEX_UNIT_SP, OverlayTokens.FONT_POPUP_HEAD_SP)
                typeface = Typeface.create(Typeface.SERIF, Typeface.BOLD)
                if (!res.source.any { it.code >= 0x2E80 }) {
                    letterSpacing = -0.02f
                }
                setLineSpacing(0f, 1.15f)
                setTextColor(palette.text)
                setTextIsSelectable(true)
            }
            headRow.addView(headword, LinearLayout.LayoutParams(0, LayoutParams.WRAP_CONTENT, 1f))
            if (res.tag.isNotBlank()) {
                val tagPill = TextView(context).apply {
                    text = res.tag
                    setTextSize(TypedValue.COMPLEX_UNIT_SP, OverlayTokens.FONT_MICRO_SP)
                    typeface = Typeface.create(Typeface.SANS_SERIF, Typeface.NORMAL)
                    setTextColor(palette.textSec)
                    background = makeRoundedDrawable(context, palette.surfaceSubtle, 4f)
                    setPadding(context.dp(8), context.dp(3), context.dp(8), context.dp(3))
                }
                headRow.addView(tagPill, LinearLayout.LayoutParams(LayoutParams.WRAP_CONTENT, LayoutParams.WRAP_CONTENT).apply {
                    marginStart = context.dp(8)
                })
            }
            contentBody.addView(headRow, LinearLayout.LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT))

            addPhoneticSection(res)

            for ((idx, line) in res.explains.withIndex()) {
                val (pos, defText) = splitPos(line)
                val lineRow = LinearLayout(context).apply {
                    orientation = LinearLayout.HORIZONTAL
                    gravity = Gravity.TOP
                }
                if (pos.isNotEmpty()) {
                    val posView = TextView(context).apply {
                        text = pos
                        setTextSize(TypedValue.COMPLEX_UNIT_SP, OverlayTokens.FONT_MICRO_SP)
                        typeface = Typeface.create(Typeface.SANS_SERIF, Typeface.NORMAL)
                        setTextColor(palette.textSec)
                        background = makeRoundedDrawable(context, palette.surfaceSubtle, 4f)
                        setPadding(context.dp(6), context.dp(2), context.dp(6), context.dp(2))
                    }
                    lineRow.addView(posView, LinearLayout.LayoutParams(LayoutParams.WRAP_CONTENT, LayoutParams.WRAP_CONTENT).apply {
                        marginEnd = context.dp(8)
                        topMargin = context.dp(2)
                    })
                }
                val tv = TextView(context).apply {
                    text = if (defText.isNotEmpty()) defText else line
                    setTextSize(TypedValue.COMPLEX_UNIT_SP, OverlayTokens.FONT_BODY_SP)
                    typeface = Typeface.create(Typeface.SANS_SERIF, Typeface.NORMAL)
                    setLineSpacing(0f, 1.5f)
                    setTextColor(palette.text)
                    setTextIsSelectable(true)
                }
                lineRow.addView(tv, LinearLayout.LayoutParams(0, LayoutParams.WRAP_CONTENT, 1f))
                contentBody.addView(lineRow, LinearLayout.LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT).apply {
                    if (idx > 0) topMargin = context.dp(6)
                })
            }

            if (res.exchange.isNotBlank()) {
                val exView = TextView(context).apply {
                    text = "词形变化：${res.exchange}"
                    setTextSize(TypedValue.COMPLEX_UNIT_SP, OverlayTokens.FONT_CONTROL_SP)
                    typeface = Typeface.create(Typeface.SANS_SERIF, Typeface.NORMAL)
                    setLineSpacing(0f, 1.4f)
                    setTextColor(palette.textSec)
                }
                contentBody.addView(exView, LinearLayout.LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT).apply {
                    topMargin = context.dp(10)
                })
            }

            if (res.offline) {
                val moreBtn = TextView(context).apply {
                    text = "联网查详释"
                    gravity = Gravity.CENTER
                    disableDefaultFocusHighlight()
                    setTextSize(TypedValue.COMPLEX_UNIT_SP, OverlayTokens.FONT_CONTROL_SP)
                    typeface = Typeface.create(Typeface.SANS_SERIF, Typeface.NORMAL)
                    setTextColor(palette.accent)
                    background = makeRipplePill(context, palette.accentSoft, palette.surfacePress, OverlayTokens.RADIUS_SM_DP)
                    setPadding(context.dp(14), 0, context.dp(14), 0)
                    setOnClickListener {
                        startLookup(res.source, forceOnline = true, rememberClip = false)
                    }
                }
                contentBody.addView(
                    moreBtn,
                    LinearLayout.LayoutParams(LayoutParams.WRAP_CONTENT, context.dp(OverlayTokens.TOUCH_TARGET_DP)).apply {
                        topMargin = context.dp(12)
                    },
                )
            }
        } else {
            sourceText.maxLines = 3
            sourceText.visibility = View.VISIBLE
            sourceText.text = res.source
            sourceDivider.visibility = View.VISIBLE

            val canSave = res.source.length <= 40 && !res.source.contains('\n')
            saveBtn.visibility = if (canSave) View.VISIBLE else View.GONE
            if (canSave) updateSaveButtonStyle(res.saved)

            val transView = TextView(context).apply {
                text = res.translation
                setTextSize(TypedValue.COMPLEX_UNIT_SP, OverlayTokens.FONT_BODY_SP)
                typeface = Typeface.create(Typeface.SANS_SERIF, Typeface.NORMAL)
                setLineSpacing(0f, 1.55f)
                setTextColor(palette.text)
                setTextIsSelectable(true)
            }
            contentBody.addView(transView, LinearLayout.LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT))
        }
    }

    private fun splitPos(line: String): Pair<String, String> {
        val s = line.trim()
        val lower = s.lowercase()
        for (p in posPrefixes) {
            if (lower.startsWith(p)) {
                return s.substring(0, p.length) to s.substring(p.length).trim()
            }
        }
        return "" to s
    }

    private fun addPhoneticSection(res: OverlayLookupResult) {
        val raw = res.phonetic.trim()
        if (raw.isEmpty()) return
        val ukMatch = Regex("英\\s*(/[^/]+/)").find(raw)
        val usMatch = Regex("美\\s*(/[^/]+/)").find(raw)
        val phonColumn = LinearLayout(context).apply {
            orientation = LinearLayout.VERTICAL
            disableDefaultFocusHighlight()
        }
        var rowIndex = 0
        if (ukMatch != null) {
            addPhoneticRow(phonColumn, "英音", ukMatch.groupValues[1], false, res.source, rowIndex++)
        }
        if (usMatch != null) {
            addPhoneticRow(phonColumn, "美音", usMatch.groupValues[1], true, res.source, rowIndex++)
        }
        if (rowIndex == 0) {
            val cleaned = raw.trim('/', ' ')
            if (cleaned.isNotEmpty()) {
                val preferUS = OverlayBridge.runtimeConfig.preferUS
                addPhoneticRow(phonColumn, "发音", "/$cleaned/", preferUS, res.source, 0)
            }
        }
        if (phonColumn.childCount > 0) {
            contentBody.addView(
                phonColumn,
                LinearLayout.LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT).apply {
                    topMargin = context.dp(6)
                    bottomMargin = context.dp(8)
                },
            )
        }
    }

    private fun addPhoneticRow(parent: LinearLayout, label: String, ipa: String, us: Boolean, word: String, index: Int) {
        val row = LinearLayout(context).apply {
            orientation = LinearLayout.HORIZONTAL
            gravity = Gravity.CENTER_VERTICAL
            disableDefaultFocusHighlight()
        }
        val btn = makePronounceButton(label, us, word).apply {
            contentDescription = "朗读$label $word"
        }
        row.addView(btn, LinearLayout.LayoutParams(context.dp(60), context.dp(OverlayTokens.TOUCH_TARGET_DP)))
        val ipaView = TextView(context).apply {
            text = ipa
            setTextSize(TypedValue.COMPLEX_UNIT_SP, OverlayTokens.FONT_HELPER_SP)
            typeface = Typeface.create(Typeface.SANS_SERIF, Typeface.NORMAL)
            setTextColor(palette.textMuted)
            gravity = Gravity.CENTER_VERTICAL
            setTextIsSelectable(true)
        }
        row.addView(ipaView, LinearLayout.LayoutParams(0, LayoutParams.WRAP_CONTENT, 1f).apply {
            marginStart = context.dp(12)
        })
        parent.addView(row, LinearLayout.LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT).apply {
            if (index > 0) topMargin = context.dp(4)
        })
    }

    private fun makePronounceButton(label: String, us: Boolean, word: String): TextView = TextView(context).apply {
        text = label
        gravity = Gravity.CENTER
        contentDescription = "朗读$label"
        setTextSize(TypedValue.COMPLEX_UNIT_SP, OverlayTokens.FONT_HELPER_SP)
        typeface = Typeface.create(Typeface.SANS_SERIF, Typeface.NORMAL)
        maxLines = 1
        minimumWidth = context.dp(56)
        disableDefaultFocusHighlight()
        setTextColor(palette.accent)
        background = makeRipplePill(
            context,
            palette.surfaceSubtle,
            palette.surfacePress,
            OverlayTokens.RADIUS_SM_DP,
            palette.borderSubtle,
            1f,
        )
        setPadding(context.dp(8), 0, context.dp(8), 0)
        setOnClickListener {
            performHapticFeedback(HapticFeedbackConstants.KEYBOARD_TAP)
            OverlayBridge.speak(context, word, us) { ok ->
                if (!dismissed && !ok) {
                    showInlineNotice("英语语音暂不可用", isError = true)
                }
            }
        }
    }

    private class FooterButton(context: Context, label: String) : LinearLayout(context) {
        private val iconView: ImageView
        private val labelView: TextView
        private val iconSizePx = context.dp(16)
        private val gapPx = context.dp(6)

        var text: CharSequence
            get() = labelView.text
            set(value) {
                labelView.text = value
            }

        init {
            orientation = LinearLayout.HORIZONTAL
            gravity = Gravity.CENTER
            minimumHeight = context.dp(OverlayTokens.TOUCH_TARGET_DP)
            isClickable = true
            isFocusable = false
            disableDefaultFocusHighlight()

            iconView = ImageView(context).apply {
                layoutParams = LinearLayout.LayoutParams(iconSizePx, iconSizePx)
                scaleType = ImageView.ScaleType.FIT_CENTER
                importantForAccessibility = View.IMPORTANT_FOR_ACCESSIBILITY_NO
            }
            labelView = TextView(context).apply {
                text = label
                setTextSize(TypedValue.COMPLEX_UNIT_SP, OverlayTokens.FONT_CONTROL_SP)
                typeface = Typeface.create(Typeface.SANS_SERIF, Typeface.NORMAL)
                maxLines = 1
                ellipsize = TextUtils.TruncateAt.END
                gravity = Gravity.CENTER_VERTICAL
            }
            addView(iconView)
            addView(
                labelView,
                LinearLayout.LayoutParams(
                    ViewGroup.LayoutParams.WRAP_CONTENT,
                    ViewGroup.LayoutParams.WRAP_CONTENT,
                ),
            )
            updateIcon(null, 0)
        }

        fun setTextColor(color: Int) {
            labelView.setTextColor(color)
        }

        fun updateIcon(pathData: String?, color: Int) {
            val lp = labelView.layoutParams as LinearLayout.LayoutParams
            if (pathData.isNullOrEmpty()) {
                iconView.visibility = View.GONE
                iconView.setImageDrawable(null)
                lp.marginStart = 0
            } else {
                iconView.visibility = View.VISIBLE
                iconView.setImageDrawable(phosphorDrawable(context, pathData, color, 16))
                lp.marginStart = gapPx
            }
            labelView.layoutParams = lp
        }
    }

    private fun makeFooterButton(label: String, desc: String, iconPath: String? = null, onClick: () -> Unit): FooterButton = FooterButton(context, label).apply {
        contentDescription = desc
        background = makeRipplePill(context, palette.surface, palette.surfacePress, OverlayTokens.RADIUS_SM_DP)
        setTextColor(palette.textSec)
        updateFooterIcon(this, iconPath, palette.textSec)
        setOnClickListener { onClick() }
    }

    private fun updateFooterIcon(btn: FooterButton, pathData: String?, color: Int) {
        btn.updateIcon(pathData, color)
    }

    private fun styleCopyButton(color: Int) {
        copyBtn.setTextColor(color)
        updateFooterIcon(copyBtn, PhosphorPaths.COPY, color)
    }

    private fun updateSaveButtonStyle(saved: Boolean) {
        if (saved) {
            saveBtn.text = "已存"
            saveBtn.setTextColor(palette.accent)
            updateFooterIcon(saveBtn, PhosphorPaths.BOOKMARK_FILL, palette.accent)
            saveBtn.background = makeRipplePill(context, palette.accentSoft, palette.surfacePress, OverlayTokens.RADIUS_SM_DP)
        } else {
            saveBtn.text = "生词本"
            saveBtn.setTextColor(palette.accentText)
            updateFooterIcon(saveBtn, PhosphorPaths.BOOKMARK, palette.accentText)
            saveBtn.background = makeRipplePill(context, palette.accent, palette.accentPress, OverlayTokens.RADIUS_SM_DP)
        }
    }

    private fun applyTheme() {
        scrimView.setBackgroundColor(palette.scrim)
        cardContainer.background = makeRoundedDrawable(
            context,
            palette.surface,
            OverlayTokens.RADIUS_WINDOW_DP,
            palette.borderSubtle,
            1f,
        )

        badgeText.setTextColor(palette.textMuted)
        closeBtn.setImageDrawable(phosphorDrawable(context, PhosphorPaths.CLOSE, palette.textSec, 20))
        closeBtn.background = makeRipplePill(context, palette.surface, palette.surfacePress, OverlayTokens.RADIUS_SM_DP)

        sourceText.setTextColor(palette.textSec)
        sourceDivider.setBackgroundColor(palette.borderHairline)
        actionDivider.setBackgroundColor(palette.borderHairline)

        speakBtn.setTextColor(palette.textSec)
        updateFooterIcon(speakBtn, PhosphorPaths.SPEAK, palette.textSec)
        speakBtn.background = makeRipplePill(context, palette.surface, palette.surfacePress, OverlayTokens.RADIUS_SM_DP)

        styleCopyButton(if (copyBtn.isEnabled) palette.text else palette.textMuted)
        copyBtn.background = makeRipplePill(context, palette.surface, palette.surfacePress, OverlayTokens.RADIUS_SM_DP)

        openBtn.setTextColor(palette.textSec)
        openBtn.background = makeRipplePill(context, palette.surface, palette.surfacePress, OverlayTokens.RADIUS_SM_DP)

        updateSaveButtonStyle(currentResult?.saved == true)
        activeInput?.let { et ->
            et.setTextColor(palette.text)
            et.setHintTextColor(palette.textMuted)
            et.background = makeRoundedDrawable(context, palette.surfaceSubtle, OverlayTokens.RADIUS_SM_DP, palette.borderCtrl, 1f)
        }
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

internal fun View.disableDefaultFocusHighlight() {
    if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
        this.setDefaultFocusHighlightEnabled(false)
    }
}
