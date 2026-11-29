package main

import (
	_ "embed"
	"fastDictionary/internal/ocr"
)

//go:embed resources/spell_en.txt
var spellData string

func init() {
	ocr.SetSpellData(spellData)
}

func spellWordList() []string {
	return ocr.SpellWordList()
}

func hasSpellWord(word string) bool {
	return ocr.HasSpellWord(word)
}

func fixDoubledLetter(word string) string {
	return ocr.FixDoubledLetter(word)
}

func fixDoubledLetters(line string) string {
	return ocr.FixDoubledLetters(line)
}

func splitTrailingPunct(s string) (core, tail string) {
	return ocr.SplitTrailingPunct(s)
}

func fixDoubledLettersAll(text string) string {
	return ocr.FixDoubledLettersAll(text)
}
