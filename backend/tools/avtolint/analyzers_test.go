package main

import (
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"
)

func TestAnalyzers(t *testing.T) {
	testdata := analysistest.TestData()

	analysistest.Run(t, testdata, ContextLossAnalyzer, "example/internal/ctxbad", "example/internal/service")
	analysistest.Run(t, testdata, LayerBoundaryAnalyzer, "example/internal/domain")
	analysistest.Run(t, testdata, PartsInvariantAnalyzer, "parts-service/internal/repo")
	analysistest.Run(t, testdata, NoPlainPrintAnalyzer, "example/internal/printbad", "messaging-service")
	analysistest.Run(t, testdata, UntrackedGoAnalyzer, "example/internal/badgo")
	analysistest.Run(t, testdata, BigintParseAnalyzer, "example/internal/badid")
	analysistest.Run(t, testdata, RawMapUpdateAnalyzer, "example/internal/badupdate")
}
