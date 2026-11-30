package main

import (
	"math/rand"
	"testing"
	"testing/quick"

	"github.com/egoist/mygo/transfer"
)

func TestPropertyBoundedLRUInvariants(t *testing.T) {
	prop := func(seed int64, rawLimit uint8) bool {
		limit := int(rawLimit%16) + 1
		rng := rand.New(rand.NewSource(seed))
		var m map[string]int
		var order []string
		keys := []string{"a", "b", "c", "d", "e", "f", "g", "h", "i", "j", "k", "l", "m", "n", "o", "p", "q", "r"}
		for step := 0; step < 60; step++ {
			k := keys[rng.Intn(len(keys))]
			switch rng.Intn(4) {
			case 0, 1:
				putBoundedLRU(&m, &order, k, step, limit)
			case 2:
				if _, ok := m[k]; ok {
					touchLRU(&order, k)
				}
			case 3:
				order = append(order, "ghost", k)
				reconcileBoundedLRU(&m, &order, limit)
			}
			if len(m) > limit || len(order) > limit || len(m) != len(order) {
				return false
			}
			seen := make(map[string]struct{}, len(order))
			for _, okKey := range order {
				if _, dup := seen[okKey]; dup {
					return false
				}
				if _, exists := m[okKey]; !exists {
					return false
				}
				seen[okKey] = struct{}{}
			}
		}
		return true
	}
	if err := quick.Check(prop, &quick.Config{MaxCount: 200}); err != nil {
		t.Fatal(err)
	}
}

func TestPropertyCacheSnapshotIsolatesPointers(t *testing.T) {
	qc := newQueryCache("")
	orig := cachedTranslation{
		Target: "你好",
		Dict: &YoudaoDict{
			UKPhone:  "həˈləʊ",
			Explains: []string{"n. 问候"},
		},
	}
	qc.putTranslation("k1", orig)
	snap := qc.snapshotForPersist()

	orig.Dict.UKPhone = "mutated"
	orig.Dict.Explains[0] = "mutated"
	got, ok := qc.getTranslation("k1")
	if !ok {
		t.Fatal("missing cached translation")
	}
	got.Dict.UKPhone = "mutated-again"

	if snap.Translations["k1"].Dict.UKPhone != "həˈləʊ" || snap.Translations["k1"].Dict.Explains[0] != "n. 问候" {
		t.Fatalf("snapshot aliased mutable Dict pointer: %+v", snap.Translations["k1"].Dict)
	}
}

func TestPropertyClipboardTransactionAtMostOnce(t *testing.T) {
	prop := func(ops []uint8) bool {
		calls := 0
		tx := &clipboardTransaction{
			snapshot:  transfer.Data{},
			previous:  "prev",
			restoreFn: func(transfer.Data, string) { calls++ },
		}
		canceled := false
		for _, op := range ops {
			if op%2 == 0 {
				tx.cancel()
				canceled = true
			} else {
				tx.restore()
			}
		}
		if canceled && calls > 1 {
			return false
		}
		return calls <= 1
	}
	if err := quick.Check(prop, &quick.Config{MaxCount: 300}); err != nil {
		t.Fatal(err)
	}
}

func TestPropertyConfigMigrationIdempotent(t *testing.T) {
	for _, seed := range []Config{{}, DefaultConfig()} {
		cfg := seed
		_ = ensureDefaultActions(&cfg)
		if changed := ensureDefaultActions(&cfg); changed {
			t.Fatalf("second ensureDefaultActions unexpectedly mutated config")
		}
	}
}
