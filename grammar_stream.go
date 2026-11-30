package main

import "fastDictionary/internal/grammar"

func extractPartialGrammarPreview(raw string) (backbone, translation string) {
	return grammar.ExtractPartialPreview(raw)
}
