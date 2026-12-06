package column

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/uthereal/scheme-runtime-psql-go/pkg/contract"
	"github.com/uthereal/scheme-runtime-psql-go/pkg/orm/where"
)

// Test_UUIDColumn_PostgresCast verifies that PostgresCast returns the
// correct UUID cast suffix.
func Test_UUIDColumn_PostgresCast(t *testing.T) {
	c := UUIDColumn[any]{
		Column: Column[any, uuid.UUID]{Name: "id"},
	}
	assert.Equal(t, "::uuid[]", c.PostgresCast())
}

// Test_UUIDColumn_ToTypedSlice verifies that ToTypedSlice correctly handles
// uuid slices and pointer slices.
func Test_UUIDColumn_ToTypedSlice(t *testing.T) {
	c := UUIDColumn[any]{
		Column: Column[any, uuid.UUID]{Name: "id"},
	}

	u1 := uuid.MustParse("123e4567-e89b-12d3-a456-426614174000")
	u2 := uuid.MustParse("123e4567-e89b-12d3-a456-426614174001")

	// 1. Slice of uuid.UUID
	vals := []any{u1, u2}
	typed := c.ToTypedSlice(vals)
	assert.Equal(t, []uuid.UUID{u1, u2}, typed)

	// 2. Slice of pointer uuids
	ptrVals := []any{&u1, &u2, nil}
	typedPtr := c.ToTypedSlice(ptrVals)
	assert.Equal(t, []*uuid.UUID{&u1, &u2, nil}, typedPtr)

	// 3. Slice of strings parsed to uuid.UUID
	strVals := []any{
		"123e4567-e89b-12d3-a456-426614174000",
		"123e4567-e89b-12d3-a456-426614174001",
	}
	typedFromStr := c.ToTypedSlice(strVals)
	assert.Equal(t, []uuid.UUID{u1, u2}, typedFromStr)

	// 4. Empty slice
	empty := c.ToTypedSlice([]any{})
	assert.Equal(t, []uuid.UUID{}, empty)
}

func Test_UUIDColumn_Comparisons(t *testing.T) {
	c := UUIDColumn[any]{
		Column: Column[any, uuid.UUID]{Name: "id"},
	}
	u := uuid.MustParse("123e4567-e89b-12d3-a456-426614174000")

	tests := []struct {
		name   string
		cond   contract.Where
		wantOp contract.ComparisonOperator
	}{
		{name: "Gt", cond: c.Gt(u), wantOp: contract.OpGreaterThan},
		{name: "Gte", cond: c.Gte(u), wantOp: contract.OpGreaterThanOrEqual},
		{name: "Lt", cond: c.Lt(u), wantOp: contract.OpLessThan},
		{name: "Lte", cond: c.Lte(u), wantOp: contract.OpLessThanOrEqual},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			bw, ok := tt.cond.(where.BasicWhere)
			assert.True(t, ok)
			assert.Equal(t, "id", bw.Column)
			assert.Equal(t, tt.wantOp, bw.Operator)
			assert.Equal(t, u, bw.Value)
			assert.Equal(t, contract.BoolAnd, bw.Boolean)
		})
	}
}
