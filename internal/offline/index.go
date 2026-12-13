package offline

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"io"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"time"
)

const (
	fdixMagic      = "FDIX"
	fdixVersion    = 1
	fdixHeaderSize = 40
	entrySlotSize  = 12
	lemmaSlotSize  = 12
	recHeaderSize  = 12
	flagHasTag     = 1 << 0
)

type flatIndex struct {
	data       []byte
	entries    []byte
	lemmas     []byte
	blob       []byte
	entryCount int
	lemmaCount int
	unmap      func() error
}

func (idx *flatIndex) close() error {
	if idx == nil || idx.unmap == nil {
		return nil
	}
	fn := idx.unmap
	idx.unmap = nil
	idx.data = nil
	idx.entries = nil
	idx.lemmas = nil
	idx.blob = nil
	idx.entryCount = 0
	idx.lemmaCount = 0
	return fn()
}

func parseFlatIndex(data []byte, wantSize, wantMod int64, checkMeta bool) (*flatIndex, bool) {
	if len(data) < fdixHeaderSize {
		return nil, false
	}
	if string(data[0:4]) != fdixMagic {
		return nil, false
	}
	if binary.LittleEndian.Uint32(data[4:8]) != fdixVersion {
		return nil, false
	}
	if checkMeta {
		if int64(binary.LittleEndian.Uint64(data[8:16])) != wantSize ||
			int64(binary.LittleEndian.Uint64(data[16:24])) != wantMod {
			return nil, false
		}
	}
	entryCountU := uint64(binary.LittleEndian.Uint32(data[24:28]))
	lemmaCountU := uint64(binary.LittleEndian.Uint32(data[28:32]))
	blobOffset := binary.LittleEndian.Uint64(data[32:40])
	maxCount := uint64(math.MaxInt) / entrySlotSize
	if entryCountU == 0 || entryCountU > maxCount || lemmaCountU > maxCount {
		return nil, false
	}
	entriesEnd := uint64(fdixHeaderSize) + entryCountU*entrySlotSize
	lemmasEnd := entriesEnd + lemmaCountU*lemmaSlotSize
	if entriesEnd < uint64(fdixHeaderSize) || lemmasEnd < entriesEnd || lemmasEnd != blobOffset || blobOffset > uint64(len(data)) {
		return nil, false
	}
	return &flatIndex{
		data:       data,
		entries:    data[fdixHeaderSize:entriesEnd],
		lemmas:     data[entriesEnd:lemmasEnd],
		blob:       data[blobOffset:],
		entryCount: int(entryCountU),
		lemmaCount: int(lemmaCountU),
	}, true
}

func loadFlatIndexFile(path string, srcSize, srcMod int64) (*flatIndex, bool) {
	data, unmap, err := readFlatIndexBytes(path)
	if err != nil {
		return nil, false
	}
	idx, ok := parseFlatIndex(data, srcSize, srcMod, true)
	if !ok {
		if unmap != nil {
			_ = unmap()
		}
		return nil, false
	}
	idx.unmap = unmap
	return idx, true
}

func writeFlatIndexFile(path string, data []byte) error {
	dir := filepath.Dir(path)
	f, err := os.CreateTemp(dir, filepath.Base(path)+".tmp-*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		_ = os.Remove(tmp)
		return err
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		_ = os.Remove(tmp)
		return err
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	var lastErr error
	attempts := 1
	if runtime.GOOS == "windows" {
		attempts = 3
	}
	for i := 0; i < attempts; i++ {
		if err := os.Rename(tmp, path); err == nil {
			return nil
		} else {
			lastErr = err
			if i+1 < attempts {
				time.Sleep(time.Duration(i+1) * 20 * time.Millisecond)
			}
		}
	}
	_ = os.Remove(tmp)
	return lastErr
}

func (idx *flatIndex) entryKey(i int) []byte {
	off := i * entrySlotSize
	kOff := binary.LittleEndian.Uint32(idx.entries[off : off+4])
	kLen := binary.LittleEndian.Uint16(idx.entries[off+8 : off+10])
	end := uint64(kOff) + uint64(kLen)
	if end > uint64(len(idx.blob)) {
		return nil
	}
	return idx.blob[kOff:end]
}

func (idx *flatIndex) entryFlags(i int) uint16 {
	off := i * entrySlotSize
	return binary.LittleEndian.Uint16(idx.entries[off+10 : off+12])
}

func (idx *flatIndex) decodeEntry(i int) Entry {
	off := i * entrySlotSize
	rOff := uint64(binary.LittleEndian.Uint32(idx.entries[off+4 : off+8]))
	if rOff+recHeaderSize > uint64(len(idx.blob)) {
		return Entry{}
	}
	h := idx.blob[rOff : rOff+recHeaderSize]
	wLen := uint64(binary.LittleEndian.Uint16(h[0:2]))
	pLen := uint64(binary.LittleEndian.Uint16(h[2:4]))
	tLen := uint64(binary.LittleEndian.Uint32(h[4:8]))
	tagLen := uint64(binary.LittleEndian.Uint16(h[8:10]))
	exLen := uint64(binary.LittleEndian.Uint16(h[10:12]))
	pos := rOff + recHeaderSize
	if pos+wLen+pLen+tLen+tagLen+exLen > uint64(len(idx.blob)) {
		return Entry{}
	}
	e := Entry{
		Word:        string(idx.blob[pos : pos+wLen]),
		Phonetic:    string(idx.blob[pos+wLen : pos+wLen+pLen]),
		Translation: string(idx.blob[pos+wLen+pLen : pos+wLen+pLen+tLen]),
	}
	pos += wLen + pLen + tLen
	if tagLen > 0 {
		e.Tag = string(idx.blob[pos : pos+tagLen])
	}
	pos += tagLen
	if exLen > 0 {
		e.Exchange = string(idx.blob[pos : pos+exLen])
	}
	return e
}

func (idx *flatIndex) findEntry(key []byte) (int, bool) {
	i := sort.Search(idx.entryCount, func(i int) bool {
		return bytes.Compare(idx.entryKey(i), key) >= 0
	})
	if i < idx.entryCount && bytes.Equal(idx.entryKey(i), key) {
		return i, true
	}
	return i, false
}

func (idx *flatIndex) findLemma(form []byte) (int, bool) {
	i := sort.Search(idx.lemmaCount, func(i int) bool {
		off := i * lemmaSlotSize
		fOff := binary.LittleEndian.Uint32(idx.lemmas[off : off+4])
		fLen := binary.LittleEndian.Uint16(idx.lemmas[off+8 : off+10])
		end := uint64(fOff) + uint64(fLen)
		if end > uint64(len(idx.blob)) {
			return true
		}
		return bytes.Compare(idx.blob[fOff:end], form) >= 0
	})
	if i >= idx.lemmaCount {
		return 0, false
	}
	off := i * lemmaSlotSize
	fOff := binary.LittleEndian.Uint32(idx.lemmas[off : off+4])
	fLen := binary.LittleEndian.Uint16(idx.lemmas[off+8 : off+10])
	end := uint64(fOff) + uint64(fLen)
	if end > uint64(len(idx.blob)) || !bytes.Equal(idx.blob[fOff:end], form) {
		return 0, false
	}
	entryIdx := int(binary.LittleEndian.Uint32(idx.lemmas[off+4 : off+8]))
	if entryIdx < 0 || entryIdx >= idx.entryCount {
		return 0, false
	}
	return entryIdx, true
}

func lowerASCIIBytes(dst, src []byte) []byte {
	dst = dst[:0]
	for _, b := range src {
		if b >= 'A' && b <= 'Z' {
			b += 'a' - 'A'
		}
		dst = append(dst, b)
	}
	return dst
}

func buildFlatIndex(r io.Reader, srcSize, srcMod int64) (*flatIndex, error) {
	type rawEntry struct {
		keyOff uint32
		recOff uint32
		keyLen uint16
		flags  uint16
		seq    uint32
	}
	type rawLemma struct {
		formOff uint32
		keyOff  uint32
		formLen uint16
		keyLen  uint16
		seq     uint32
	}

	initBlob := 64 * 1024
	if srcSize > 0 {
		est := int(srcSize) * 3
		if est > initBlob && est < 128<<20 {
			initBlob = est
		}
	}
	blob := make([]byte, 0, initBlob)
	entries := make([]rawEntry, 0, 65536)
	lemmas := make([]rawLemma, 0, 65536)

	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 64*1024), 1024*1024)
	var keyScratch []byte
	var formScratch []byte
	var seq uint32

	for sc.Scan() {
		line := sc.Bytes()
		if len(line) == 0 {
			continue
		}
		c0, rest, ok := bytes.Cut(line, []byte{'\t'})
		if !ok {
			continue
		}
		c1, rest, ok := bytes.Cut(rest, []byte{'\t'})
		if !ok {
			continue
		}
		c2, rest, _ := bytes.Cut(rest, []byte{'\t'})
		c3, c4, _ := bytes.Cut(rest, []byte{'\t'})
		if idx := bytes.IndexByte(c4, '\t'); idx >= 0 {
			c4 = c4[:idx]
		}

		w := bytes.TrimSpace(c0)
		if len(w) == 0 || len(w) > 0xFFFF {
			continue
		}
		phon := bytes.TrimSpace(c1)
		trans := bytes.TrimSpace(c2)
		tag := bytes.TrimSpace(c3)
		exch := bytes.TrimSpace(c4)
		if len(phon) > 0xFFFF || len(tag) > 0xFFFF || len(exch) > 0xFFFF {
			continue
		}

		keyScratch = lowerASCIIBytes(keyScratch, w)
		if len(keyScratch) > 0xFFFF {
			continue
		}
		keyOff := uint32(len(blob))
		blob = append(blob, keyScratch...)

		recOff := uint32(len(blob))
		var hdr [recHeaderSize]byte
		binary.LittleEndian.PutUint16(hdr[0:2], uint16(len(w)))
		binary.LittleEndian.PutUint16(hdr[2:4], uint16(len(phon)))
		binary.LittleEndian.PutUint32(hdr[4:8], uint32(len(trans)))
		binary.LittleEndian.PutUint16(hdr[8:10], uint16(len(tag)))
		binary.LittleEndian.PutUint16(hdr[10:12], uint16(len(exch)))
		blob = append(blob, hdr[:]...)
		blob = append(blob, w...)
		blob = append(blob, phon...)
		blob = append(blob, trans...)
		blob = append(blob, tag...)
		blob = append(blob, exch...)

		var flags uint16
		if len(tag) > 0 {
			flags |= flagHasTag
		}
		seq++
		entries = append(entries, rawEntry{
			keyOff: keyOff,
			recOff: recOff,
			keyLen: uint16(len(keyScratch)),
			flags:  flags,
			seq:    seq,
		})

		if len(exch) > 0 {
			rem := exch
			for len(rem) > 0 {
				var seg []byte
				seg, rem, _ = bytes.Cut(rem, []byte{'/'})
				k, v, ok := bytes.Cut(seg, []byte{':'})
				if !ok || (len(k) == 1 && (k[0] == '0' || k[0] == '1')) {
					continue
				}
				v = bytes.TrimSpace(v)
				if len(v) == 0 || len(v) > 0xFFFF {
					continue
				}
				formScratch = lowerASCIIBytes(formScratch, v)
				if len(formScratch) == 0 || len(formScratch) > 0xFFFF || bytes.Equal(formScratch, keyScratch) {
					continue
				}
				fOff := uint32(len(blob))
				blob = append(blob, formScratch...)
				lemmas = append(lemmas, rawLemma{
					formOff: fOff,
					keyOff:  keyOff,
					formLen: uint16(len(formScratch)),
					keyLen:  uint16(len(keyScratch)),
					seq:     seq,
				})
			}
		}
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	if len(entries) == 0 {
		return nil, nil
	}

	slices.SortFunc(entries, func(a, b rawEntry) int {
		ka := blob[a.keyOff : a.keyOff+uint32(a.keyLen)]
		kb := blob[b.keyOff : b.keyOff+uint32(b.keyLen)]
		if c := bytes.Compare(ka, kb); c != 0 {
			return c
		}
		if a.seq < b.seq {
			return -1
		}
		if a.seq > b.seq {
			return 1
		}
		return 0
	})
	dedupE := entries[:0]
	for i := 0; i < len(entries); i++ {
		if i+1 < len(entries) {
			k1 := blob[entries[i].keyOff : entries[i].keyOff+uint32(entries[i].keyLen)]
			k2 := blob[entries[i+1].keyOff : entries[i+1].keyOff+uint32(entries[i+1].keyLen)]
			if bytes.Equal(k1, k2) {
				continue
			}
		}
		dedupE = append(dedupE, entries[i])
	}
	entries = dedupE

	slices.SortFunc(lemmas, func(a, b rawLemma) int {
		fa := blob[a.formOff : a.formOff+uint32(a.formLen)]
		fb := blob[b.formOff : b.formOff+uint32(b.formLen)]
		if c := bytes.Compare(fa, fb); c != 0 {
			return c
		}
		if a.seq < b.seq {
			return -1
		}
		if a.seq > b.seq {
			return 1
		}
		return 0
	})

	type resolvedLemma struct {
		formOff  uint32
		entryIdx uint32
		formLen  uint16
	}
	resolved := make([]resolvedLemma, 0, len(lemmas))
	for i := 0; i < len(lemmas); i++ {
		if i > 0 {
			fPrev := blob[lemmas[i-1].formOff : lemmas[i-1].formOff+uint32(lemmas[i-1].formLen)]
			fCur := blob[lemmas[i].formOff : lemmas[i].formOff+uint32(lemmas[i].formLen)]
			if bytes.Equal(fPrev, fCur) {
				continue
			}
		}
		baseKey := blob[lemmas[i].keyOff : lemmas[i].keyOff+uint32(lemmas[i].keyLen)]
		pos := sort.Search(len(entries), func(j int) bool {
			kj := blob[entries[j].keyOff : entries[j].keyOff+uint32(entries[j].keyLen)]
			return bytes.Compare(kj, baseKey) >= 0
		})
		if pos < len(entries) {
			kj := blob[entries[pos].keyOff : entries[pos].keyOff+uint32(entries[pos].keyLen)]
			if bytes.Equal(kj, baseKey) {
				resolved = append(resolved, resolvedLemma{
					formOff:  lemmas[i].formOff,
					entryIdx: uint32(pos),
					formLen:  lemmas[i].formLen,
				})
			}
		}
	}

	entriesBytesLen := uint64(len(entries)) * entrySlotSize
	lemmasBytesLen := uint64(len(resolved)) * lemmaSlotSize
	blobOffset := uint64(fdixHeaderSize) + entriesBytesLen + lemmasBytesLen
	buf := make([]byte, blobOffset+uint64(len(blob)))

	copy(buf[0:4], fdixMagic)
	binary.LittleEndian.PutUint32(buf[4:8], fdixVersion)
	binary.LittleEndian.PutUint64(buf[8:16], uint64(srcSize))
	binary.LittleEndian.PutUint64(buf[16:24], uint64(srcMod))
	binary.LittleEndian.PutUint32(buf[24:28], uint32(len(entries)))
	binary.LittleEndian.PutUint32(buf[28:32], uint32(len(resolved)))
	binary.LittleEndian.PutUint64(buf[32:40], blobOffset)

	p := fdixHeaderSize
	for _, e := range entries {
		binary.LittleEndian.PutUint32(buf[p:p+4], e.keyOff)
		binary.LittleEndian.PutUint32(buf[p+4:p+8], e.recOff)
		binary.LittleEndian.PutUint16(buf[p+8:p+10], e.keyLen)
		binary.LittleEndian.PutUint16(buf[p+10:p+12], e.flags)
		p += entrySlotSize
	}
	for _, l := range resolved {
		binary.LittleEndian.PutUint32(buf[p:p+4], l.formOff)
		binary.LittleEndian.PutUint32(buf[p+4:p+8], l.entryIdx)
		binary.LittleEndian.PutUint16(buf[p+8:p+10], l.formLen)
		p += lemmaSlotSize
	}
	copy(buf[blobOffset:], blob)

	idx, _ := parseFlatIndex(buf, srcSize, srcMod, false)
	return idx, nil
}
