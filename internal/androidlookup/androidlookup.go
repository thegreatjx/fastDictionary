package androidlookup

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/egoist/mygo"
)

const pluginID = "androidlookup"

func Speak(text string, us bool) bool {
	if text == "" {
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	err := mygo.Native(pluginID).Call(ctx, "speak", map[string]any{
		"text": text,
		"us":   us,
	}, nil)
	return err == nil
}

func StopSpeak() {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	_ = mygo.Native(pluginID).Call(ctx, "stop", nil, nil)
}

// NotifyGoReady informs the Kotlin host that Go listeners are wired and passes
// the current theme/translation configuration.
func NotifyGoReady(cfg OverlayConfig) error {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	return mygo.Native(pluginID).Call(ctx, "ready", cfg, nil)
}

// SyncConfig updates the Kotlin overlay's visual theme and language metadata.
func SyncConfig(cfg OverlayConfig) error {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	return mygo.Native(pluginID).Call(ctx, "sync_config", cfg, nil)
}

// GetOverlayStatus queries Android's SYSTEM_ALERT_WINDOW grant and service status.
func GetOverlayStatus() OverlayStatus {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	var st OverlayStatus
	_ = mygo.Native(pluginID).Call(ctx, "overlay_status", nil, &st)
	return st
}

// RequestOverlayPermission opens Android's "Display over other apps" settings page.
func RequestOverlayPermission() error {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	return mygo.Native(pluginID).Call(ctx, "request_overlay_permission", nil, nil)
}

// SetFloatingEnabled is kept for legacy callers; enabling now opens a single-shot card without a persistent ball.
func SetFloatingEnabled(enabled bool) (OverlayStatus, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	var st OverlayStatus
	err := mygo.Native(pluginID).Call(ctx, "set_floating_enabled", map[string]any{
		"enabled": enabled,
	}, &st)
	return st, err
}

// GetOverlayEntryMode reads the persisted overlay entry mode ("tile" or "off"; legacy "ball" migrates to "tile").
func GetOverlayEntryMode() string {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	var resp struct {
		Mode string `json:"mode"`
	}
	if err := mygo.Native(pluginID).Call(ctx, "get_entry_mode", nil, &resp); err != nil {
		return "tile"
	}
	return normalizeEntryModeString(resp.Mode)
}

func normalizeEntryModeString(mode string) string {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case "off":
		return "off"
	default:
		return "tile"
	}
}

// SetOverlayEntryMode persists the overlay entry mode and applies service state immediately.
func SetOverlayEntryMode(mode string) (OverlayStatus, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	var st OverlayStatus
	err := mygo.Native(pluginID).Call(ctx, "set_entry_mode", map[string]any{
		"mode": mode,
	}, &st)
	return st, err
}

// DeliverLookupResult sends a completed lookup/translation response to the Kotlin overlay card.
func DeliverLookupResult(res LookupResult) error {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	return mygo.Native(pluginID).Call(ctx, "deliver_lookup", res, nil)
}

// DeliverVocabResult sends a vocabulary save/unsave acknowledgement back to Kotlin.
func DeliverVocabResult(res VocabToggleResult) error {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	return mygo.Native(pluginID).Call(ctx, "deliver_vocab", res, nil)
}

// OnLookupRequest registers a handler for overlay translation/dictionary requests from Kotlin.
func OnLookupRequest(fn func(LookupRequest)) func() {
	return mygo.Native(pluginID).On("overlay_lookup", func(data []byte) {
		var req LookupRequest
		if err := json.Unmarshal(data, &req); err != nil {
			return
		}
		fn(req)
	})
}

// OnVocabToggle registers a handler for vocabulary bookmark toggles from the overlay card.
func OnVocabToggle(fn func(VocabToggleRequest)) func() {
	return mygo.Native(pluginID).On("overlay_vocab", func(data []byte) {
		var req VocabToggleRequest
		if err := json.Unmarshal(data, &req); err != nil {
			return
		}
		fn(req)
	})
}

// OnOverlayStateChanged registers a handler invoked when the overlay service starts/stops
// externally (e.g. dragged to bottom dismiss target or toggled via Quick Settings Tile).
func OnOverlayStateChanged(fn func(OverlayStatus)) func() {
	return mygo.Native(pluginID).On("overlay_state", func(data []byte) {
		var st OverlayStatus
		if err := json.Unmarshal(data, &st); err != nil {
			return
		}
		fn(st)
	})
}
