package main

import (
	"golang.org/x/tools/go/analysis/multichecker"
)

func main() {
	multichecker.Main(
		ContextLossAnalyzer,
		LayerBoundaryAnalyzer,
		PartsInvariantAnalyzer,
		NoPlainPrintAnalyzer,
		UntrackedGoAnalyzer,
		BigintParseAnalyzer,
		RawMapUpdateAnalyzer,
	)
}
