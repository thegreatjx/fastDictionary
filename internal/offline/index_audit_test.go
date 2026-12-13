package offline

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
)

func TestParseFlatIndexRejectsNegativeLemmaCount32Bit(t *testing.T) {
	buf := make([]byte, fdixHeaderSize+entrySlotSize)
	copy(buf[0:4], fdixMagic)
	binary.LittleEndian.PutUint32(buf[4:8], fdixVersion)
	binary.LittleEndian.PutUint32(buf[24:28], 1)
	binary.LittleEndian.PutUint32(buf[28:32], 0x80000000)
	binary.LittleEndian.PutUint64(buf[32:40], uint64(len(buf)))

	if idx, ok := parseFlatIndex(buf, 0, 0, false); ok || idx != nil {
		t.Fatalf("parseFlatIndex accepted overflow lemmaCount: %+v", idx)
	}
}

func TestLoadFlatIndexFileUnmapsOnCorruptHeader(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "bad.fdix")
	if err := os.WriteFile(path, []byte("BAD_HEADER_DATA"), 0o644); err != nil {
		t.Fatalf("write corrupt file: %v", err)
	}
	if idx, ok := loadFlatIndexFile(path, 15, 0); ok || idx != nil {
		t.Fatalf("expected corrupt fdix to fail, got %+v", idx)
	}
	if err := os.Remove(path); err != nil {
		t.Fatalf("failed to remove corrupt fdix after load failure (possible leaked handle/mmap): %v", err)
	}
}
