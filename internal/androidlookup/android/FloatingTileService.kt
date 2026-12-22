package dev.mygo

import android.app.PendingIntent
import android.content.Intent
import android.net.Uri
import android.os.Build
import android.provider.Settings
import android.service.quicksettings.Tile
import android.service.quicksettings.TileService

/**
 * Android Quick Settings Tile ("fast悬浮译") allowing one-tap toggle of the floating
 * translation bubble directly from the notification shade from any app.
 */
class FloatingTileService : TileService() {

    override fun onStartListening() {
        super.onStartListening()
        syncTileState()
    }

    override fun onClick() {
        super.onClick()
        if (OverlayBridge.serviceRunning.get()) {
            OverlayBridge.stopFloatingService(this)
            updateTile(active = false)
            return
        }

        if (!OverlayBridge.hasOverlayPermission(this)) {
            val intent = Intent(
                Settings.ACTION_MANAGE_OVERLAY_PERMISSION,
                Uri.parse("package:$packageName"),
            ).apply {
                addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
            }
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
            return
        }

        OverlayBridge.startFloatingService(this)
        updateTile(active = true)
    }

    private fun syncTileState() {
        updateTile(active = OverlayBridge.serviceRunning.get())
    }

    private fun updateTile(active: Boolean) {
        val tile = qsTile ?: return
        tile.label = "fast悬浮译"
        tile.state = if (active) Tile.STATE_ACTIVE else Tile.STATE_INACTIVE
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
            tile.subtitle = if (active) "已开启" else "点击开启"
        }
        tile.updateTile()
    }
}
