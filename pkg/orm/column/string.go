package column

import (
	"strings"

	"github.com/uthereal/scheme-runtime-psql-go/pkg/contract"
	"github.com/uthereal/scheme-runtime-psql-go/pkg/orm/where"
)

// StringColumn represents a strongly-typed column schema for string-based
// fields.
type StringColumn[Model any, Type ~string] struct {
	Column[Model, Type]
}

// likeEscapeReplacer escapes SQL LIKE/ILIKE metacharacters (\, %, _) in a
// single pass using PostgreSQL's default backslash escape character.
var likeEscapeReplacer = strings.NewReplacer(
	`\`, `\\`,
	`%`, `\%`,
	`_`, `\_`,
)

// Contains returns a condition checking if this column contains the
// specified substring (e.g., LIKE %val%).
func (c StringColumn[Model, Type]) Contains(val string) contract.Where {
	return where.BasicWhere{
		Column:   c.Name,
		Operator: contract.OpLike,
		Value:    "%" + likeEscapeReplacer.Replace(val) + "%",
		Boolean:  contract.BoolAnd,
	}
}

// ContainsFold returns a case-insensitive condition checking if this
// column contains the substring.
func (c StringColumn[Model, Type]) ContainsFold(val string) contract.Where {
	return where.BasicWhere{
		Column:   c.Name,
		Operator: contract.OpILike,
		Value:    "%" + likeEscapeReplacer.Replace(val) + "%",
		Boolean:  contract.BoolAnd,
	}
}

// HasPrefix returns a condition checking if this column starts with the
// specified prefix (e.g., LIKE val%).
func (c StringColumn[Model, Type]) HasPrefix(val string) contract.Where {
	return where.BasicWhere{
		Column:   c.Name,
		Operator: contract.OpLike,
		Value:    likeEscapeReplacer.Replace(val) + "%",
		Boolean:  contract.BoolAnd,
	}
}

// HasSuffix returns a condition checking if this column ends with the
// specified suffix (e.g., LIKE %val).
func (c StringColumn[Model, Type]) HasSuffix(val string) contract.Where {
	return where.BasicWhere{
		Column:   c.Name,
		Operator: contract.OpLike,
		Value:    "%" + likeEscapeReplacer.Replace(val),
		Boolean:  contract.BoolAnd,
	}
}

// Like returns a SQL pattern-matching condition (e.g., column LIKE
// pattern).
func (c StringColumn[Model, Type]) Like(pattern string) contract.Where {
	return where.BasicWhere{
		Column:   c.Name,
		Operator: contract.OpLike,
		Value:    pattern,
		Boolean:  contract.BoolAnd,
	}
}

// ILike returns a case-insensitive SQL pattern-matching condition (e.g.,
// column ILIKE pattern).
func (c StringColumn[Model, Type]) ILike(pattern string) contract.Where {
	return where.BasicWhere{
		Column:   c.Name,
		Operator: contract.OpILike,
		Value:    pattern,
		Boolean:  contract.BoolAnd,
	}
}

// TextSearchMatch returns a full-text search matching condition against the
// query string (e.g., column @@ query).
func (c StringColumn[Model, Type]) TextSearchMatch(
	query string,
) contract.Where {
	return where.BasicWhere{
		Column:   c.Name,
		Operator: contract.OpTextSearchMatch,
		Value:    query,
		Boolean:  contract.BoolAnd,
	}
}
