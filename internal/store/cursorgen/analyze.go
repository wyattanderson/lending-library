package main

import (
	"errors"
	"fmt"
	"strings"

	"github.com/rqlite/sql"
	"github.com/sqlc-dev/plugin-sdk-go/plugin"
)

// The nullable ID cast (e.g. member_id_blob) identifies the sqlc model and
// its identity kind without singularizing table names or keeping a registry.
func analyze(
	q *plugin.Query,
	params map[string]*plugin.Column,
	id *plugin.Column,
) (adapter, error) {
	model, ok := strings.CutSuffix(id.Type.GetName(), "_id_blob")
	if !ok || model == "" || id.NotNull || q.Cmd != ":many" {
		return adapter{}, errors.New(
			"expected a :many query with a nullable <model>_id_blob after_id",
		)
	}
	stmt, err := sql.NewParser(strings.NewReader(q.Text)).ParseStatement()
	if err != nil {
		return adapter{}, err
	}
	outer, ok := stmt.(*sql.SelectStatement)
	if !ok {
		return adapter{}, errors.New("expected SELECT")
	}
	page, cmp, err := boundary(outer, params, id)
	if err != nil {
		return adapter{}, err
	}
	left, columns := cmp.X.(*sql.ExprList)
	right, values := cmp.Y.(*sql.ExprList)
	if !columns || !values || len(left.Exprs) < 2 || len(left.Exprs) != len(right.Exprs) ||
		(cmp.Op != sql.GT && cmp.Op != sql.LT) {
		return adapter{}, errors.New(
			"expected a strict tuple comparison (key, id) > (...) or < (...)",
		)
	}
	if len(page.OrderingTerms) != len(left.Exprs) || len(outer.OrderingTerms) != len(left.Exprs) {
		return adapter{}, errors.New("ORDER BY must match the cursor tuple length")
	}

	a := adapter{Query: q.Name, Model: goName(model)}
	fields := make(map[string]bool)
	used := make(map[string]bool)
	for i, expr := range left.Exprs {
		col, err := orderedColumn(q, page, outer, i, expr, cmp.Op == sql.LT)
		if err != nil {
			return adapter{}, err
		}
		p := binding(params, right.Exprs[i])
		if i == len(left.Exprs)-1 {
			if col.Name != "id" || p != id || col.Type.GetName() != "blob" {
				return adapter{}, errors.New("cursor must end in id bound to after_id")
			}
			break
		}
		if p == nil || !strings.HasPrefix(p.Name, "after_") || p == id || !p.NotNull ||
			p.Type.GetName() != col.Type.GetName() || used[p.Name] || fields[col.Name] {
			return adapter{}, fmt.Errorf(
				"%s needs a distinct, type-matched after_ parameter",
				col.Name,
			)
		}
		used[p.Name], fields[col.Name] = true, true
		var typ string
		switch col.Type.GetName() {
		case "text":
			typ = "string"
		case "integer":
			typ = "int64"
		default:
			return adapter{}, fmt.Errorf(
				"unsupported cursor type %s for %s",
				col.Type.GetName(),
				col.Name,
			)
		}
		a.Keys = append(a.Keys, key{Field: goName(col.Name), Param: goName(p.Name), Type: typ})
	}
	return a, nil
}

// The page limit can belong to a correlated subquery. Only inspect the
// WHERE of that SELECT, never a comparison from a sibling or parent scope.
func boundary(
	outer *sql.SelectStatement,
	params map[string]*plugin.Column,
	id *plugin.Column,
) (*sql.SelectStatement, *sql.BinaryExpr, error) {
	var page *sql.SelectStatement
	_, err := sql.Walk(sql.VisitFunc(func(n sql.Node) (sql.Node, error) {
		s, ok := n.(*sql.SelectStatement)
		if ok && binding(params, s.LimitExpr).GetName() == "page_size" {
			if page != nil {
				return nil, errors.New("ambiguous LIMIT page_size")
			}
			page = s
		}
		return n, nil
	}), outer)
	if err != nil {
		return nil, nil, err
	}
	if page == nil {
		return nil, nil, errors.New("missing LIMIT page_size")
	}
	var comparison *sql.BinaryExpr
	for _, expr := range sql.SplitExprTree(page.WhereExpr) {
		or, ok := expr.(*sql.BinaryExpr)
		if !ok || or.Op != sql.OR {
			continue
		}
		guard, ok := or.X.(*sql.Null)
		if !ok || guard.Op != sql.ISNULL || binding(params, guard.X) != id {
			continue
		}
		if comparison != nil {
			return nil, nil, errors.New("ambiguous after_id predicate")
		}
		comparison, _ = or.Y.(*sql.BinaryExpr)
	}
	if comparison == nil {
		return nil, nil, errors.New("expected after_id IS NULL OR tuple comparison in paged WHERE")
	}
	return page, comparison, nil
}

// sqlc rewrites named parameters as ?N. Keep the number through CAST so the
// binding is independent of spelling (e.g. checked_out_at uses after_time).
func binding(params map[string]*plugin.Column, expr sql.Expr) *plugin.Column {
	if cast, ok := expr.(*sql.CastExpr); ok {
		expr = cast.X
	}
	if bind, ok := expr.(*sql.BindExpr); ok {
		return params[bind.Name]
	}
	return nil
}

func orderedColumn(
	q *plugin.Query,
	page, outer *sql.SelectStatement,
	i int,
	expr sql.Expr,
	desc bool,
) (*plugin.Column, error) {
	term := page.OrderingTerms[i]
	result := outer.OrderingTerms[i]
	if term.X.String() != expr.String() || term.Desc.IsValid() != desc ||
		result.Desc.IsValid() != desc ||
		term.Nulls.IsValid() ||
		result.Nulls.IsValid() {
		return nil, fmt.Errorf("ORDER BY mismatch at %s", expr)
	}
	table, name := column(page, expr)
	resultTable, resultName := column(outer, result.X)
	if table == "" || table != resultTable || name != resultName {
		return nil, fmt.Errorf("expected matching plain ORDER BY columns for %s", expr)
	}
	for _, c := range q.Columns {
		if c.Name == name && c.Table.GetName() == table && c.NotNull && c.OriginalName == name {
			return c, nil
		}
	}
	return nil, fmt.Errorf("%s must be a non-null result column", expr)
}

func column(s *sql.SelectStatement, expr sql.Expr) (string, string) {
	var source sql.Source
	var name string
	switch x := expr.(type) {
	case *sql.Ident:
		source, name = s.Source, x.Name
	case *sql.QualifiedRef:
		source, name = sql.ResolveSource(s.Source, x.Table.Name), x.Column.Name
	}
	if table, ok := source.(*sql.QualifiedTableName); ok {
		return table.Name.Name, name
	}
	return "", ""
}
