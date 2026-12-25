//go:build android

package main

import (
	"fastDictionary/internal/offline"
	"time"
)

const mobileMaxDictRows = 25

type mobileDictCache struct {
	query     string
	listTab   string
	vocabVer  uint64
	recentVer uint64
	minBucket int64
	dictReady bool
	dictErr   string
	rows      []dictListRow
}

var mobileListCache mobileDictCache

func resetMobileDictCache() {
	mobileListCache = mobileDictCache{}
}

func (a *app) cachedMobileDictRows(query, listTab string) []dictListRow {
	now := time.Now()
	vocabVer := GetVocabularyStore().Version()
	a.mu.Lock()
	recentVer := a.home.recentVer
	a.mu.Unlock()
	minBucket := now.Unix() / 60
	dictReady, dictErr := offline.LoadStatus()

	if mobileListCache.query == query &&
		mobileListCache.listTab == listTab &&
		mobileListCache.vocabVer == vocabVer &&
		mobileListCache.recentVer == recentVer &&
		mobileListCache.minBucket == minBucket &&
		mobileListCache.dictReady == dictReady &&
		mobileListCache.dictErr == dictErr &&
		mobileListCache.rows != nil {
		return mobileListCache.rows
	}

	var rows []dictListRow
	if dictReady || query == "" || listTab == "saved" || listTab == "history" {
		rows = a.buildDictListRows(query, listTab, now)
		if len(rows) > mobileMaxDictRows {
			rows = rows[:mobileMaxDictRows]
		}
	}
	if rows == nil {
		rows = []dictListRow{}
	}
	mobileListCache = mobileDictCache{
		query:     query,
		listTab:   listTab,
		vocabVer:  vocabVer,
		recentVer: recentVer,
		minBucket: minBucket,
		dictReady: dictReady,
		dictErr:   dictErr,
		rows:      rows,
	}
	return rows
}
