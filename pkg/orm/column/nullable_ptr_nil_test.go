package column

import (
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/uthereal/scheme-runtime-psql-go/pkg/orm/where"
)

func Test_NullableColumns_EqPtrNeqPtr_Nil(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		eqNil  func() any
		neqNil func() any
		column string
	}{
		{
			name:   "NullableColumn",
			column: "col",
			eqNil: func() any {
				c := NullableColumn[any, int]{Column: Column[any, int]{Name: "col"}}
				return c.EqPtr(nil)
			},
			neqNil: func() any {
				c := NullableColumn[any, int]{Column: Column[any, int]{Name: "col"}}
				return c.NeqPtr(nil)
			},
		},
		{
			name:   "NullableUUIDColumn",
			column: "season_id",
			eqNil: func() any {
				c := NullableUUIDColumn[any]{UUIDColumn: UUIDColumn[any]{Column: Column[any, uuid.UUID]{Name: "season_id"}}}
				return c.EqPtr(nil)
			},
			neqNil: func() any {
				c := NullableUUIDColumn[any]{UUIDColumn: UUIDColumn[any]{Column: Column[any, uuid.UUID]{Name: "season_id"}}}
				return c.NeqPtr(nil)
			},
		},
		{
			name:   "NullableStringColumn",
			column: "name",
			eqNil: func() any {
				c := NullableStringColumn[any, string]{StringColumn: StringColumn[any, string]{Column: Column[any, string]{Name: "name"}}}
				return c.EqPtr(nil)
			},
			neqNil: func() any {
				c := NullableStringColumn[any, string]{StringColumn: StringColumn[any, string]{Column: Column[any, string]{Name: "name"}}}
				return c.NeqPtr(nil)
			},
		},
		{
			name:   "NullableNumericColumn",
			column: "score",
			eqNil: func() any {
				c := NullableNumericColumn[any, int64]{NumericColumn: NumericColumn[any, int64]{Column: Column[any, int64]{Name: "score"}}}
				return c.EqPtr(nil)
			},
			neqNil: func() any {
				c := NullableNumericColumn[any, int64]{NumericColumn: NumericColumn[any, int64]{Column: Column[any, int64]{Name: "score"}}}
				return c.NeqPtr(nil)
			},
		},
		{
			name:   "NullableArrayColumn",
			column: "tags",
			eqNil: func() any {
				c := NullableArrayColumn[any, string]{ArrayColumn: ArrayColumn[any, string]{Column: Column[any, []string]{Name: "tags"}}}
				return c.EqPtr(nil)
			},
			neqNil: func() any {
				c := NullableArrayColumn[any, string]{ArrayColumn: ArrayColumn[any, string]{Column: Column[any, []string]{Name: "tags"}}}
				return c.NeqPtr(nil)
			},
		},
		{
			name:   "NullableJSONColumn",
			column: "meta",
			eqNil: func() any {
				c := NullableJSONColumn[any, map[string]any]{JSONColumn: JSONColumn[any, map[string]any]{Column: Column[any, map[string]any]{Name: "meta"}}}
				return c.EqPtr(nil)
			},
			neqNil: func() any {
				c := NullableJSONColumn[any, map[string]any]{JSONColumn: JSONColumn[any, map[string]any]{Column: Column[any, map[string]any]{Name: "meta"}}}
				return c.NeqPtr(nil)
			},
		},
		{
			name:   "NullableByteColumn",
			column: "raw",
			eqNil: func() any {
				c := NullableByteColumn[any]{ByteColumn: ByteColumn[any]{Column: Column[any, []byte]{Name: "raw"}}}
				return c.EqPtr(nil)
			},
			neqNil: func() any {
				c := NullableByteColumn[any]{ByteColumn: ByteColumn[any]{Column: Column[any, []byte]{Name: "raw"}}}
				return c.NeqPtr(nil)
			},
		},
		{
			name:   "NullableIntervalColumn",
			column: "dur",
			eqNil: func() any {
				c := NullableIntervalColumn[any, pgtype.Interval]{IntervalColumn: IntervalColumn[any, pgtype.Interval]{Column: Column[any, pgtype.Interval]{Name: "dur"}}}
				return c.EqPtr(nil)
			},
			neqNil: func() any {
				c := NullableIntervalColumn[any, pgtype.Interval]{IntervalColumn: IntervalColumn[any, pgtype.Interval]{Column: Column[any, pgtype.Interval]{Name: "dur"}}}
				return c.NeqPtr(nil)
			},
		},
		{
			name:   "NullableGeoColumn",
			column: "loc",
			eqNil: func() any {
				c := NullableGeoColumn[any, string]{GeoColumn: GeoColumn[any, string]{Column: Column[any, string]{Name: "loc"}}}
				return c.EqPtr(nil)
			},
			neqNil: func() any {
				c := NullableGeoColumn[any, string]{GeoColumn: GeoColumn[any, string]{Column: Column[any, string]{Name: "loc"}}}
				return c.NeqPtr(nil)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			eqNull, ok := tt.eqNil().(where.NullWhere)
			require.True(t, ok)
			assert.Equal(t, tt.column, eqNull.Column)
			assert.False(t, eqNull.Not)

			neqNull, ok := tt.neqNil().(where.NullWhere)
			require.True(t, ok)
			assert.Equal(t, tt.column, neqNull.Column)
			assert.True(t, neqNull.Not)
		})
	}
}
