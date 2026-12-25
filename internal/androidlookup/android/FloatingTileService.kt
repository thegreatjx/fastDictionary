package dev.mygo

import android.app.PendingIntent
import android.content.Intent
import android.os.Build
import android.service.quicksettings.Tile
import android.service.quicksettings.TileService
import android.widget.Toast

/**
 * Android Quick Settings Tile ("fast悬浮译").
 * Behavior follows the user's persisted overlay entry mode:
 * - "tile" (default): launches a single-shot overlay card and stops the service on dismiss (no persistent ball).
 * - "off": opens a one-off dialog without any background overlay service, or guides to system long-press translate.
 */
class FloatingTileService : TileService() {

    override fun onStartListening() {
        super.onStartListening()
        syncTileState()
    }

    override fun onClick() {
        super.onClick()
        val mode = OverlayBridge.getEntryMode(this)
        if (mode == OverlayTokens.ENTRY_MODE_OFF) {
			openOneOffDialog()
			updateTile(mode = mode)
            return
        }

        if (!OverlayBridge.hasOverlayPermission(this)) {
			OverlayBridge.openOverlayPermissionSettings(this)
            return
        }
        OverlayBridge.openTileCard(this)
		updateTile(mode = mode)
    }

	private fun openOneOffDialog() {
        val intent = Intent(
			this,
			ProcessTextActivity::class.java,
        ).apply {
			action = Intent.ACTION_PROCESS_TEXT
			type = "text/plain"
            addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
        }
		try {
			if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.UPSIDE_DOWN_CAKE) {
				val pi = PendingIntent.getActivity(
					this,
					4103,
					intent,
					PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE,
				)
				startActivityAndCollapse(pi)
			} else {
				@Suppress("DEPRECATION")
				startActivityAndCollapse(intent)
			}
		} catch (e: Exception) {
			Toast.makeText(this, "可在其他应用长按选中文字 → 选择「fast词典」翻译", Toast.LENGTH_LONG).show()
        }
    }

    private fun syncTileState() {
        val mode = OverlayBridge.getEntryMode(this)
		updateTile(mode = mode)
    }

	private fun updateTile(mode: String) {
        val tile = qsTile ?: return
        tile.label = "fast悬浮译"
        when (mode) {
            OverlayTokens.ENTRY_MODE_OFF -> {
				tile.state = Tile.STATE_INACTIVE
                if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
					tile.subtitle = "长按翻译"
                }
            }
            else -> {
                tile.state = Tile.STATE_INACTIVE
                if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
                    tile.subtitle = "弹一次"
                }
            }
        }
        tile.updateTile()
    }
}
