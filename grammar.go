package main

import "fastDictionary/internal/grammar"

type SegmentRole = grammar.SegmentRole

const (
	RoleSubject   = grammar.RoleSubject
	RolePredicate = grammar.RolePredicate
	RoleObject    = grammar.RoleObject
	RoleConnector = grammar.RoleConnector
	RoleModifier  = grammar.RoleModifier
	RolePunct     = grammar.RolePunct
)

type Segment = grammar.Segment
type ClauseInfo = grammar.ClauseInfo
type PhraseInfo = grammar.PhraseInfo
type DifficultyPoint = grammar.DifficultyPoint
type SentenceAnalysisResult = grammar.SentenceAnalysisResult
type ParseOutcome = grammar.ParseOutcome
type SentenceParseResult = grammar.SentenceParseResult

const (
	parseOutcomeEmpty           = grammar.OutcomeEmpty
	parseOutcomeStructured      = grammar.OutcomeStructured
	parseOutcomeTranslationOnly = grammar.OutcomeTranslationOnly
	parseOutcomeFallbackDirect  = grammar.OutcomeFallbackDirect
	parseOutcomeFallbackArray   = grammar.OutcomeFallbackArray
	parseOutcomeFailed          = grammar.OutcomeFailed
)

func splitGrammarSentences(text string) []string {
	return grammar.SplitSentences(text)
}

func grammarParagraphs(text string) []string {
	return grammar.Paragraphs(text)
}

func grammarAnalysisText(text string) string {
	return grammar.AnalysisText(text)
}

func ParseSentenceAnalysis(raw string, original ...string) *SentenceAnalysisResult {
	return grammar.ParseSentenceAnalysis(raw, original...)
}

func ParseSentenceAnalysisDetailed(raw string, original ...string) SentenceParseResult {
	return grammar.ParseSentenceAnalysisDetailed(raw, original...)
}

func normalizeClauses(res *SentenceAnalysisResult) {
	grammar.NormalizeClauses(res)
}

func concatSegments(segments []Segment) string {
	return grammar.ConcatSegments(segments)
}

func grammarRoleLabel(role SegmentRole) string {
	return grammar.RoleLabel(role)
}

func grammarClauseLabel(info ClauseInfo) string {
	return grammar.ClauseLabel(info)
}

func grammarClauseTooltip(info ClauseInfo) string {
	return grammar.ClauseTooltip(info)
}
