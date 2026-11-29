package main

import "fastDictionary/internal/grammar"

func extractPartialJSONStringField(raw, field string) string {
	return grammar.ExtractPartialJSONStringField(raw, field)
}

func extractPartialGrammarPreview(raw string) (backbone, translation string) {
	return grammar.ExtractPartialPreview(raw)
}
