package main

import (
	"go/ast"
	"go/token"
	"go/types"
	"regexp"
	"strings"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/passes/inspect"
	"golang.org/x/tools/go/ast/inspector"
)

// ContextLossAnalyzer запрещает вызов context.Background()/context.TODO() внутри функций
// сервисных слоёв и пакетов, где контекст должен пробрасываться сверху (за исключением defer и main/init).
var ContextLossAnalyzer = &analysis.Analyzer{
	Name:     "contextloss",
	Doc:      "forbids context.Background()/context.TODO() where ctx must be propagated",
	Requires: []*analysis.Analyzer{inspect.Analyzer},
	Run:      runContextLoss,
}

// LayerBoundaryAnalyzer гарантирует чистоту доменного слоя internal/domain:
// запрещены импорты repository, handler, grpc, service, gin, pgx, redis.
var LayerBoundaryAnalyzer = &analysis.Analyzer{
	Name: "layerboundary",
	Doc:  "enforces Clean Architecture dependency direction for internal/domain",
	Run:  runLayerBoundary,
}

// PartsInvariantAnalyzer контролирует доменный инвариант quantity >= 0 в parts-service:
// запрещает строковые SQL/ES фильтры с quantity > 0 и quantity >= 1.
var PartsInvariantAnalyzer = &analysis.Analyzer{
	Name:     "partsinvariant",
	Doc:      "forbids quantity > 0 and quantity >= 1 filters in parts-service (use quantity >= 0)",
	Requires: []*analysis.Analyzer{inspect.Analyzer},
	Run:      runPartsInvariant,
}

// NoPlainPrintAnalyzer запрещает fmt.Print* и log.Print*/Fatal* в продакшн-коде
// вместо структурированного log/slog (pkg/logger).
var NoPlainPrintAnalyzer = &analysis.Analyzer{
	Name:     "noplainprint",
	Doc:      "forbids fmt.Print* and stdlib log.Print*/Fatal*/Panic* in production packages (use log/slog)",
	Requires: []*analysis.Analyzer{inspect.Analyzer},
	Run:      runNoPlainPrint,
}

// UntrackedGoAnalyzer запрещает голые операторы go вне errgroup / отслеживаемого жизненного цикла.
var UntrackedGoAnalyzer = &analysis.Analyzer{
	Name:     "untrackedgo",
	Doc:      "forbids raw go statements outside errgroup or tracked lifecycle shutdown",
	Requires: []*analysis.Analyzer{inspect.Analyzer},
	Run:      runUntrackedGo,
}

// BigintParseAnalyzer контролирует Bigint Standard (int64 для всех ID при парсинге строк).
var BigintParseAnalyzer = &analysis.Analyzer{
	Name:     "bigintparse",
	Doc:      "enforces 64-bit parsing for entity IDs (forbids 32-bit ParseUint/ParseInt on IDs)",
	Requires: []*analysis.Analyzer{inspect.Analyzer},
	Run:      runBigintParse,
}

// RawMapUpdateAnalyzer запрещает передачу невалидированных ключей map в squirrel.UpdateBuilder.Set/SetMap.
var RawMapUpdateAnalyzer = &analysis.Analyzer{
	Name:     "rawmapupdate",
	Doc:      "forbids non-literal column keys in squirrel.UpdateBuilder.Set and dynamic maps in SetMap",
	Requires: []*analysis.Analyzer{inspect.Analyzer},
	Run:      runRawMapUpdate,
}

var (
	qtyGreaterZeroRe = regexp.MustCompile(`(?i)\bquantity\s*(?:>\s*0|>=\s*1)\b`)
	forbiddenDomain  = []string{
		"/internal/repository",
		"/internal/handler",
		"/internal/grpc",
		"/internal/service",
		"github.com/gin-gonic/gin",
		"github.com/jackc/pgx",
		"github.com/redis/go-redis",
	}
	ctxRequiredPackages = []string{
		"/internal/service",
		"/internal/repository",
		"/internal/events",
		"/internal/search",
		"/internal/outbox",
		"/internal/grpc",
		"/internal/handler",
	}
)

func isProductionFile(pass *analysis.Pass, f *ast.File) bool {
	if f == nil {
		return false
	}
	filename := pass.Fset.File(f.Pos()).Name()
	if strings.HasSuffix(filename, "_test.go") {
		return false
	}
	for _, cg := range f.Comments {
		for _, c := range cg.List {
			if strings.Contains(c.Text, "Code generated") && strings.Contains(c.Text, "DO NOT EDIT") {
				return false
			}
		}
	}
	return true
}

func hasDirectiveComment(pass *analysis.Pass, f *ast.File, pos token.Pos, directive string) bool {
	if f == nil {
		return false
	}
	line := pass.Fset.Position(pos).Line
	for _, cg := range f.Comments {
		for _, c := range cg.List {
			cLine := pass.Fset.Position(c.Pos()).Line
			if (cLine == line || cLine == line-1) && strings.Contains(c.Text, directive) {
				return true
			}
		}
	}
	return false
}

func fieldListHasContext(info *types.Info, params *ast.FieldList) bool {
	if params == nil {
		return false
	}
	for _, field := range params.List {
		t := info.TypeOf(field.Type)
		if t != nil && t.String() == "context.Context" {
			return true
		}
	}
	return false
}

func isCtxRequiredLayer(pkgPath string) bool {
	for _, sub := range ctxRequiredPackages {
		if strings.Contains(pkgPath, sub) || strings.HasSuffix(pkgPath, sub) {
			return true
		}
	}
	return strings.HasPrefix(pkgPath, "messaging-service")
}

func runContextLoss(pass *analysis.Pass) (interface{}, error) {
	pkgPath := pass.Pkg.Path()
	isInternal := strings.Contains(pkgPath, "/internal/")
	isMsg := strings.HasPrefix(pkgPath, "messaging-service")
	if !isInternal && !isMsg {
		return nil, nil
	}
	mustPropagateAll := isCtxRequiredLayer(pkgPath)

	insp := pass.ResultOf[inspect.Analyzer].(*inspector.Inspector)

	fileByNode := make(map[string]*ast.File, len(pass.Files))
	for _, f := range pass.Files {
		fileByNode[pass.Fset.File(f.Pos()).Name()] = f
	}

	type scopeState struct {
		hasCtx   bool
		isRootFn bool
		inDefer  int
	}
	var stack []scopeState

	nodeFilter := []ast.Node{
		(*ast.FuncDecl)(nil),
		(*ast.FuncLit)(nil),
		(*ast.DeferStmt)(nil),
		(*ast.CallExpr)(nil),
	}

	insp.Nodes(nodeFilter, func(n ast.Node, push bool) bool {
		switch x := n.(type) {
		case *ast.FuncDecl:
			if push {
				f := fileByNode[pass.Fset.File(x.Pos()).Name()]
				if !isProductionFile(pass, f) {
					return false
				}
				name := x.Name.Name
				isRoot := x.Recv == nil && (name == "main" || strings.HasPrefix(name, "init") || name == "InitDB" || name == "InitElasticsearch" || strings.HasPrefix(name, "New"))
				stack = append(stack, scopeState{
					hasCtx:   fieldListHasContext(pass.TypesInfo, x.Type.Params),
					isRootFn: isRoot,
				})
			} else if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
			return true

		case *ast.FuncLit:
			if push {
				parentHasCtx := len(stack) > 0 && stack[len(stack)-1].hasCtx
				parentRoot := len(stack) > 0 && stack[len(stack)-1].isRootFn
				inDefer := len(stack) > 0 && stack[len(stack)-1].inDefer > 0
				hasCtx := parentHasCtx || fieldListHasContext(pass.TypesInfo, x.Type.Params)
				deferDepth := 0
				if inDefer {
					deferDepth = 1
				}
				stack = append(stack, scopeState{hasCtx: hasCtx, isRootFn: parentRoot, inDefer: deferDepth})
			} else if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
			return true

		case *ast.DeferStmt:
			if len(stack) > 0 {
				if push {
					stack[len(stack)-1].inDefer++
				} else {
					stack[len(stack)-1].inDefer--
				}
			}
			return true

		case *ast.CallExpr:
			if !push || len(stack) == 0 {
				return true
			}
			top := stack[len(stack)-1]
			if top.inDefer > 0 {
				return true
			}
			sel, ok := x.Fun.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			if sel.Sel.Name != "Background" && sel.Sel.Name != "TODO" {
				return true
			}
			pkgIdent, ok := sel.X.(*ast.Ident)
			if !ok {
				return true
			}
			obj := pass.TypesInfo.Uses[pkgIdent]
			pkgName, ok := obj.(*types.PkgName)
			if !ok || pkgName.Imported().Path() != "context" {
				return true
			}
			f := fileByNode[pass.Fset.File(x.Pos()).Name()]
			if hasDirectiveComment(pass, f, x.Pos(), "avtolint:allow-bg") {
				return true
			}
			if top.hasCtx {
				pass.Reportf(x.Pos(), "contextloss: context.%s() called inside function that already has context.Context; pass ctx instead", sel.Sel.Name)
			} else if mustPropagateAll && !top.isRootFn {
				pass.Reportf(x.Pos(), "contextloss: context.%s() called in %s without ctx parameter; add ctx context.Context", sel.Sel.Name, pkgPath)
			}
		}
		return true
	})

	return nil, nil
}

func runLayerBoundary(pass *analysis.Pass) (interface{}, error) {
	if !strings.HasSuffix(pass.Pkg.Path(), "/internal/domain") {
		return nil, nil
	}
	for _, f := range pass.Files {
		if !isProductionFile(pass, f) {
			continue
		}
		for _, imp := range f.Imports {
			path := strings.Trim(imp.Path.Value, `"`)
			for _, bad := range forbiddenDomain {
				if strings.Contains(path, bad) {
					pass.Reportf(imp.Pos(), "layerboundary: internal/domain must not import %q", path)
				}
			}
		}
	}
	return nil, nil
}

func runPartsInvariant(pass *analysis.Pass) (interface{}, error) {
	if !strings.HasPrefix(pass.Pkg.Path(), "parts-service/") {
		return nil, nil
	}
	insp := pass.ResultOf[inspect.Analyzer].(*inspector.Inspector)
	fileByNode := make(map[string]*ast.File, len(pass.Files))
	for _, f := range pass.Files {
		fileByNode[pass.Fset.File(f.Pos()).Name()] = f
	}

	insp.Preorder([]ast.Node{(*ast.BasicLit)(nil)}, func(n ast.Node) {
		lit := n.(*ast.BasicLit)
		if lit.Kind != token.STRING {
			return
		}
		f := fileByNode[pass.Fset.File(lit.Pos()).Name()]
		if !isProductionFile(pass, f) {
			return
		}
		if hasDirectiveComment(pass, f, lit.Pos(), "avtolint:allow-qty") {
			return
		}
		if qtyGreaterZeroRe.MatchString(lit.Value) {
			pass.Reportf(lit.Pos(), "partsinvariant: forbidden 'quantity > 0' or 'quantity >= 1' in parts-service; defective parts (0) must stay visible (use 'quantity >= 0')")
		}
	})
	return nil, nil
}

func runNoPlainPrint(pass *analysis.Pass) (interface{}, error) {
	insp := pass.ResultOf[inspect.Analyzer].(*inspector.Inspector)
	fileByNode := make(map[string]*ast.File, len(pass.Files))
	for _, f := range pass.Files {
		fileByNode[pass.Fset.File(f.Pos()).Name()] = f
	}

	insp.Preorder([]ast.Node{(*ast.CallExpr)(nil)}, func(n ast.Node) {
		call := n.(*ast.CallExpr)
		f := fileByNode[pass.Fset.File(call.Pos()).Name()]
		if !isProductionFile(pass, f) {
			return
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok {
			return
		}
		ident, ok := sel.X.(*ast.Ident)
		if !ok {
			return
		}
		obj := pass.TypesInfo.Uses[ident]
		pkgName, ok := obj.(*types.PkgName)
		if !ok {
			return
		}
		impPath := pkgName.Imported().Path()
		fn := sel.Sel.Name
		isBadFmt := impPath == "fmt" && strings.HasPrefix(fn, "Print")
		isBadLog := impPath == "log" && (strings.HasPrefix(fn, "Print") || strings.HasPrefix(fn, "Fatal") || strings.HasPrefix(fn, "Panic"))
		if !isBadFmt && !isBadLog {
			return
		}
		if hasDirectiveComment(pass, f, call.Pos(), "avtolint:allow-print") {
			return
		}
		pass.Reportf(call.Pos(), "noplainprint: use structured log/slog (pkg/logger) instead of %s.%s", impPath, fn)
	})
	return nil, nil
}

func runUntrackedGo(pass *analysis.Pass) (interface{}, error) {
	insp := pass.ResultOf[inspect.Analyzer].(*inspector.Inspector)
	fileByNode := make(map[string]*ast.File, len(pass.Files))
	for _, f := range pass.Files {
		fileByNode[pass.Fset.File(f.Pos()).Name()] = f
	}

	insp.Preorder([]ast.Node{(*ast.GoStmt)(nil)}, func(n ast.Node) {
		stmt := n.(*ast.GoStmt)
		f := fileByNode[pass.Fset.File(stmt.Pos()).Name()]
		if !isProductionFile(pass, f) {
			return
		}
		if hasDirectiveComment(pass, f, stmt.Pos(), "avtolint:allow-go") {
			return
		}
		pass.Reportf(stmt.Pos(), "untrackedgo: raw 'go' goroutine outside errgroup; use errgroup.Group.Go or tracked WaitGroup shutdown (//avtolint:allow-go)")
	})
	return nil, nil
}

func exprMentionsID(e ast.Expr) bool {
	found := false
	ast.Inspect(e, func(n ast.Node) bool {
		if found {
			return false
		}
		switch x := n.(type) {
		case *ast.Ident:
			if strings.Contains(strings.ToLower(x.Name), "id") {
				found = true
				return false
			}
		case *ast.BasicLit:
			if x.Kind == token.STRING && strings.Contains(strings.ToLower(x.Value), "id") {
				found = true
				return false
			}
		}
		return true
	})
	return found
}

func runBigintParse(pass *analysis.Pass) (interface{}, error) {
	insp := pass.ResultOf[inspect.Analyzer].(*inspector.Inspector)
	fileByNode := make(map[string]*ast.File, len(pass.Files))
	for _, f := range pass.Files {
		fileByNode[pass.Fset.File(f.Pos()).Name()] = f
	}

	insp.Preorder([]ast.Node{(*ast.CallExpr)(nil)}, func(n ast.Node) {
		call := n.(*ast.CallExpr)
		f := fileByNode[pass.Fset.File(call.Pos()).Name()]
		if !isProductionFile(pass, f) {
			return
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok {
			return
		}
		ident, ok := sel.X.(*ast.Ident)
		if !ok {
			return
		}
		obj := pass.TypesInfo.Uses[ident]
		pkgName, ok := obj.(*types.PkgName)
		if !ok || pkgName.Imported().Path() != "strconv" {
			return
		}
		fn := sel.Sel.Name
		if (fn != "ParseUint" && fn != "ParseInt") || len(call.Args) != 3 {
			return
		}
		lit, ok := call.Args[2].(*ast.BasicLit)
		if !ok || lit.Kind != token.INT || lit.Value != "32" {
			return
		}
		if hasDirectiveComment(pass, f, call.Pos(), "avtolint:allow-32bit") {
			return
		}
		if fn == "ParseUint" {
			pass.Reportf(call.Pos(), "bigintparse: strconv.ParseUint(..., 32) truncates Bigint IDs; use strconv.ParseInt(..., 10, 64)")
			return
		}
		if exprMentionsID(call.Args[0]) {
			pass.Reportf(call.Pos(), "bigintparse: strconv.ParseInt(..., 32) on ID truncates Bigint; use bitSize 64")
		}
	})
	return nil, nil
}

func isSquirrelUpdateBuilder(t types.Type) bool {
	if t == nil {
		return false
	}
	s := t.String()
	return strings.HasSuffix(s, "github.com/Masterminds/squirrel.UpdateBuilder")
}

func runRawMapUpdate(pass *analysis.Pass) (interface{}, error) {
	insp := pass.ResultOf[inspect.Analyzer].(*inspector.Inspector)
	fileByNode := make(map[string]*ast.File, len(pass.Files))
	for _, f := range pass.Files {
		fileByNode[pass.Fset.File(f.Pos()).Name()] = f
	}

	insp.Preorder([]ast.Node{(*ast.CallExpr)(nil)}, func(n ast.Node) {
		call := n.(*ast.CallExpr)
		f := fileByNode[pass.Fset.File(call.Pos()).Name()]
		if !isProductionFile(pass, f) {
			return
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok {
			return
		}
		method := sel.Sel.Name
		if method != "Set" && method != "SetMap" {
			return
		}
		if !isSquirrelUpdateBuilder(pass.TypesInfo.TypeOf(sel.X)) {
			return
		}
		if hasDirectiveComment(pass, f, call.Pos(), "avtolint:allow-dynamic-update") {
			return
		}
		if method == "Set" && len(call.Args) == 2 {
			if _, isLit := call.Args[0].(*ast.BasicLit); !isLit {
				pass.Reportf(call.Pos(), "rawmapupdate: squirrel.UpdateBuilder.Set column must be a string literal or whitelisted branch, not dynamic key")
			}
			return
		}
		if method == "SetMap" && len(call.Args) == 1 {
			comp, ok := call.Args[0].(*ast.CompositeLit)
			if !ok {
				pass.Reportf(call.Pos(), "rawmapupdate: squirrel.UpdateBuilder.SetMap must use explicit literal map keys, not unvalidated dynamic map")
				return
			}
			for _, elt := range comp.Elts {
				kv, ok := elt.(*ast.KeyValueExpr)
				if !ok {
					pass.Reportf(call.Pos(), "rawmapupdate: squirrel.UpdateBuilder.SetMap must use string literal keys")
					return
				}
				if _, isLit := kv.Key.(*ast.BasicLit); !isLit {
					pass.Reportf(call.Pos(), "rawmapupdate: squirrel.UpdateBuilder.SetMap key must be a string literal")
					return
				}
			}
		}
	})
	return nil, nil
}
