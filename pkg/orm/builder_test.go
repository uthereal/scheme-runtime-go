package orm

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/uthereal/scheme-runtime-psql-go/pkg/contract"
	"github.com/uthereal/scheme-runtime-psql-go/pkg/grammar"
	"github.com/uthereal/scheme-runtime-psql-go/pkg/orm/aip160/fields"
	"github.com/uthereal/scheme-runtime-psql-go/pkg/orm/order"
	"github.com/uthereal/scheme-runtime-psql-go/pkg/orm/where"
	freightv1 "go.einride.tech/aip/proto/gen/einride/example/freight/v1"
)

// dummyDecimalSubject is a dummy decimal subject for testing.
type dummyDecimalSubject struct{}

// mockRelation is a mock relation implementation for testing.
type mockRelation struct{}

// Eq performs an equal comparison.
func (d dummyDecimalSubject) Eq(
	val pgtype.Numeric,
) contract.Where {
	return where.BasicWhere{
		Column:   "price",
		Operator: contract.OpEqual,
		Value:    val,
	}
}

// Neq performs a not-equal comparison.
func (d dummyDecimalSubject) Neq(
	val pgtype.Numeric,
) contract.Where {
	return where.BasicWhere{
		Column:   "price",
		Operator: contract.OpNotEqual,
		Value:    val,
	}
}

// Gt performs a greater-than comparison.
func (d dummyDecimalSubject) Gt(
	val pgtype.Numeric,
) contract.Where {
	return where.BasicWhere{
		Column:   "price",
		Operator: contract.OpGreaterThan,
		Value:    val,
	}
}

// Gte performs a greater-than-or-equal comparison.
func (d dummyDecimalSubject) Gte(
	val pgtype.Numeric,
) contract.Where {
	return where.BasicWhere{
		Column:   "price",
		Operator: contract.OpGreaterThanOrEqual,
		Value:    val,
	}
}

// Lt performs a less-than comparison.
func (d dummyDecimalSubject) Lt(
	val pgtype.Numeric,
) contract.Where {
	return where.BasicWhere{
		Column:   "price",
		Operator: contract.OpLessThan,
		Value:    val,
	}
}

// Lte performs a less-than-or-equal comparison.
func (d dummyDecimalSubject) Lte(
	val pgtype.Numeric,
) contract.Where {
	return where.BasicWhere{
		Column:   "price",
		Operator: contract.OpLessThanOrEqual,
		Value:    val,
	}
}

// GetRelationQuery returns the query state provider for the relation.
func (r mockRelation) GetRelationQuery() contract.QueryStateProvider {
	return nil
}

// EagerLoad implements the EagerLoad method for mockRelation.
func (r mockRelation) EagerLoad(
	_ context.Context,
	_ contract.DB,
	_ []testModel,
) error {
	return nil
}

// Test_QueryBuilder_ColumnsAST tests standard and nullable columns.
func Test_QueryBuilder_ColumnsAST(t *testing.T) {
	// 1. Base Column Check
	eqCond := testSchema.Email.Eq("test@example.com").(where.BasicWhere)
	assert.Equal(t, "email", eqCond.Column)
	assert.Equal(t, contract.OpEqual, eqCond.Operator)
	assert.Equal(t, "test@example.com", eqCond.Value)

	inCond := testSchema.Email.In("a", "b").(where.InWhere)
	assert.Equal(t, "email", inCond.Column)
	require.Len(t, inCond.Values, 2)
	assert.Equal(t, "a", inCond.Values[0])
	assert.Equal(t, "b", inCond.Values[1])
	assert.False(t, inCond.Not)

	// 2. Nullable Pointer Checks (EqPtr / NeqPtr)
	someAge := 25
	ageCondVal := testSchema.Age.EqPtr(&someAge).(where.BasicWhere)
	assert.Equal(t, "age", ageCondVal.Column)
	assert.Equal(t, contract.OpEqual, ageCondVal.Operator)
	assert.Equal(t, 25, ageCondVal.Value)

	// 3. String wildcard methods
	containsCond := testSchema.Email.Contains("example").(where.BasicWhere)
	assert.Equal(t, contract.OpLike, containsCond.Operator)
	assert.Equal(t, "%example%", containsCond.Value)

	prefixCond := testSchema.Email.HasPrefix("admin").(where.BasicWhere)
	assert.Equal(t, contract.OpLike, prefixCond.Operator)
	assert.Equal(t, "admin%", prefixCond.Value)
}

// Test_QueryBuilder_TerminalExecutions tests execution of queries.
func Test_QueryBuilder_TerminalExecutions(t *testing.T) {
	ctx := context.Background()
	compiler := grammar.NewPostgresGrammar()

	// 1. Test Get & Dynamic Hydration via Reflection
	mRows := &mockRows{
		cols: []string{"id", "email"},
		records: [][]any{
			{int64(1), "alice@example.com"},
			{int64(2), "bob@example.com"},
		},
	}
	db := &mockDb{queryRows: mRows}

	qb := NewQueryBuilder[testModel, testMutator](
		db,
		compiler,
		testTable,
		testModelHydrate,
		testMutatorDehydrate,
	)

	results, err := qb.Where(testSchema.ID.Gt(1)).Get(ctx)
	require.NoError(t, err)
	require.Len(t, results, 2)

	assert.Equal(t, int64(1), results[0].ID)
	assert.Equal(t, "alice@example.com", results[0].Email)
	assert.Equal(t, int64(2), results[1].ID)
	assert.Equal(t, "bob@example.com", results[1].Email)

	// 2. Test Count aggregate scan
	db.queryRowValue = &mockRow{value: int64(42)}
	count, err := qb.Count(ctx)
	require.NoError(t, err)
	assert.Equal(t, uint64(42), count)

	// 3. Test Exists Check
	exists, err := qb.Exists(ctx)
	require.NoError(t, err)
	assert.True(t, exists)

	// 4. Test Paginate checks
	mRowsPagination := &mockRows{
		cols: []string{"id", "email"},
		records: [][]any{
			{int64(10), "p1@example.com"},
			{int64(11), "p2@example.com"},
			{int64(12), "p3@example.com"},
		},
	}
	db.queryRows = mRowsPagination
	paginated, err := qb.Paginate(ctx, 2, 0)
	require.NoError(t, err)
	assert.True(t, paginated.HasMore)
	require.Len(t, paginated.Items, 2)
}

// Test_QueryBuilder_TerminalExecutions_ErrorPaths tests query execution
// error flows.
func Test_QueryBuilder_TerminalExecutions_ErrorPaths(t *testing.T) {
	ctx := context.Background()
	compiler := grammar.NewPostgresGrammar()

	// 1. Test Exists error path when Count fails
	db := &mockDb{
		queryRowValue: &mockRow{err: errors.New("mock count error")},
	}
	qb := NewQueryBuilder[testModel, testMutator](
		db,
		compiler,
		testTable,
		testModelHydrate,
		testMutatorDehydrate,
	)
	exists, err := qb.Exists(ctx)
	assert.Error(t, err)
	assert.False(t, exists)
	assert.Contains(t, err.Error(), "mock count error")

	// 2. Test Get error path when rows.Err() fails
	mRows := &mockRows{
		cols: []string{"id", "email"},
		records: [][]any{
			{int64(1), "alice@example.com"},
		},
		rowsErr: errors.New("mock rows.Err error"),
	}
	dbErr := &mockDb{queryRows: mRows}
	qbErr := NewQueryBuilder[testModel, testMutator](
		dbErr,
		compiler,
		testTable,
		testModelHydrate,
		testMutatorDehydrate,
	)
	_, err = qbErr.Get(ctx)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "mock rows.Err error")

	// 3. Test PaginateAip158 error path when cloned.Get fails
	dbGetErr := &mockDb{queryErr: errors.New("mock query error")}
	qbGetErr := NewQueryBuilder[testModel, testMutator](
		dbGetErr,
		compiler,
		testTable,
		testModelHydrate,
		testMutatorDehydrate,
	)
	req := &freightv1.ListShippersRequest{PageSize: 5}
	_, err = qbGetErr.PaginateAip158(ctx, req, 10)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "mock query error")

	// 4. Test Get scan error
	mRowsScanErr := &mockRows{
		cols: []string{"id", "email"},
		records: [][]any{
			{"not-an-int", "alice@example.com"},
		},
	}
	dbGetScanErr := &mockDb{queryRows: mRowsScanErr}
	qbGetScanErr := NewQueryBuilder[testModel, testMutator](
		dbGetScanErr,
		compiler,
		testTable,
		testModelHydrate,
		testMutatorDehydrate,
	)
	_, err = qbGetScanErr.Get(ctx)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "failed scanning database row")

	// 5. Test PaginateAip158 token parsing error
	qbToken := NewQueryBuilder[testModel, testMutator](
		&mockDb{},
		compiler,
		testTable,
		testModelHydrate,
		testMutatorDehydrate,
	)
	reqTokenErr := &freightv1.ListShippersRequest{
		PageSize:  2,
		PageToken: "invalid-token",
	}
	_, err = qbToken.PaginateAip158(ctx, reqTokenErr, 10)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "failed to parse page token")
}

// Test_QueryBuilder_PaginateAip158 tests AIP-158 pagination implementation.
func Test_QueryBuilder_PaginateAip158(t *testing.T) {
	ctx := context.Background()
	compiler := grammar.NewPostgresGrammar()

	db := &mockDb{}
	qb := NewQueryBuilder[testModel, testMutator](
		db,
		compiler,
		testTable,
		testModelHydrate,
		testMutatorDehydrate,
	)

	// 1. First Page - mock DB has more records than PageSize
	mRows1 := &mockRows{
		cols: []string{"id", "email"},
		records: [][]any{
			{int64(10), "p1@example.com"},
			{int64(11), "p2@example.com"},
			{int64(12), "p3@example.com"},
		},
	}
	db.queryRows = mRows1

	req1 := &freightv1.ListShippersRequest{
		PageSize:  2,
		PageToken: "",
	}

	res1, err := qb.PaginateAip158(ctx, req1, 10)
	require.NoError(t, err)
	require.Len(t, res1.Items, 2)
	assert.Equal(t, int64(10), res1.Items[0].ID)
	assert.Equal(t, int64(11), res1.Items[1].ID)
	assert.NotEmpty(t, res1.NextPageToken)

	// 2. Second Page - using the returned NextPageToken
	mRows2 := &mockRows{
		cols: []string{"id", "email"},
		records: [][]any{
			{int64(12), "p3@example.com"},
			{int64(13), "p4@example.com"},
		},
	}
	db.queryRows = mRows2

	req2 := &freightv1.ListShippersRequest{
		PageSize:  2,
		PageToken: res1.NextPageToken,
	}

	res2, err := qb.PaginateAip158(ctx, req2, 10)
	require.NoError(t, err)
	require.Len(t, res2.Items, 2)
	assert.Equal(t, int64(12), res2.Items[0].ID)
	assert.Equal(t, int64(13), res2.Items[1].ID)
	assert.Empty(t, res2.NextPageToken)

	// 3. Invalid Page Token
	reqInvalid := &freightv1.ListShippersRequest{
		PageSize:  2,
		PageToken: "invalid-token",
	}
	_, errInvalid := qb.PaginateAip158(ctx, reqInvalid, 10)
	require.Error(t, errInvalid)

	// 4. DB Query Error
	dbErr := &mockDb{queryErr: errors.New("aip158 get failed")}
	qbErr := NewQueryBuilder[testModel, testMutator](
		dbErr,
		compiler,
		testTable,
		testModelHydrate,
		testMutatorDehydrate,
	)
	req3 := &freightv1.ListShippersRequest{
		PageSize: 2,
	}
	_, errErr := qbErr.PaginateAip158(ctx, req3, 10)
	require.Error(t, errErr)

	// 5. Unspecified Page Size (defaults to defaultPageSize)
	mRowsDefaultSize := &mockRows{
		cols: []string{"id", "email"},
		records: [][]any{
			{int64(10), "p1@example.com"},
		},
	}
	db.queryRows = mRowsDefaultSize
	reqDefaultSize := &freightv1.ListShippersRequest{
		PageSize:  0,
		PageToken: "",
	}
	resDefault, err := qb.PaginateAip158(ctx, reqDefaultSize, 10)
	require.NoError(t, err)
	require.Len(t, resDefault.Items, 1)
}

// Test_QueryBuilder_OrderByAip132 tests ordering of AIP-132 standards.
func Test_QueryBuilder_OrderByAip132(t *testing.T) {
	g := grammar.NewPostgresGrammar()

	mapColumnNameToOrderFunc := map[string]func(
		direction contract.SortDirection,
	) contract.Order{
		"id": func(dir contract.SortDirection) contract.Order {
			return order.ColumnOrder{Column: "id", Direction: dir}
		},
		"email": func(dir contract.SortDirection) contract.Order {
			return order.ColumnOrder{Column: "email", Direction: dir}
		},
		"settings.profile.age": func(
			dir contract.SortDirection,
		) contract.Order {
			return order.RawOrder{
				Sql:       "(settings -> 'profile' ->> 'age')::INTEGER",
				Direction: dir,
			}
		},
	}

	successTests := []struct {
		name        string
		orderBy     string
		expectedSql string
	}{
		{
			name:        "Empty string",
			orderBy:     "",
			expectedSql: `SELECT "id", "email" FROM "public"."users"`,
		},
		{
			name:        "Whitespace string",
			orderBy:     "   ",
			expectedSql: `SELECT "id", "email" FROM "public"."users"`,
		},
		{
			name:        "Single column default/ascending",
			orderBy:     "id",
			expectedSql: `SELECT "id", "email" FROM "public"."users" ORDER BY "id" ASC`,
		},
		{
			name:        "Single column explicitly descending",
			orderBy:     "email desc",
			expectedSql: `SELECT "id", "email" FROM "public"."users" ORDER BY "email" DESC`,
		},
		{
			name:        "Multiple columns mixed",
			orderBy:     "email desc, id",
			expectedSql: `SELECT "id", "email" FROM "public"."users" ORDER BY "email" DESC, "id" ASC`,
		},
		{
			name:        "Nested JSON field path with raw cast",
			orderBy:     "settings.profile.age desc",
			expectedSql: `SELECT "id", "email" FROM "public"."users" ORDER BY (settings -> 'profile' ->> 'age')::INTEGER DESC`,
		},
	}

	errorTests := []struct {
		name          string
		orderBy       string
		expectedError string
	}{
		{
			name:          "Unsupported column",
			orderBy:       "password",
			expectedError: "sorting by field \"password\" is not supported",
		},
		{
			name:          "Syntax error",
			orderBy:       "id,,email",
			expectedError: "invalid order_by syntax",
		},
	}

	for _, tc := range successTests {
		t.Run(tc.name, func(t *testing.T) {
			qb := NewQueryBuilder[testModel, testMutator](
				&mockDb{},
				g,
				testTable,
				testModelHydrate,
				testMutatorDehydrate,
			)

			res, err := qb.OrderByAip132(tc.orderBy, mapColumnNameToOrderFunc)
			require.NoError(t, err)
			assert.NotNil(t, res)

			sql, _ := g.CompileSelect(qb)
			assert.Equal(t, tc.expectedSql, sql)
		})
	}

	for _, tc := range errorTests {
		t.Run(tc.name, func(t *testing.T) {
			qb := NewQueryBuilder[testModel, testMutator](
				&mockDb{},
				g,
				testTable,
				testModelHydrate,
				testMutatorDehydrate,
			)

			res, err := qb.OrderByAip132(tc.orderBy, mapColumnNameToOrderFunc)
			require.Error(t, err)
			assert.Nil(t, res)
			assert.Contains(t, err.Error(), tc.expectedError)
		})
	}
}

// Test_QueryBuilder_WhereAip160 tests the AIP-160 filter transpilation.
func Test_QueryBuilder_WhereAip160(t *testing.T) {
	g := grammar.NewPostgresGrammar()

	globalFields := []contract.Aip160Field[contract.Where]{
		fields.NewStringField[
			string,
			contract.Where,
		](testSchema.Name),
		fields.NewStringField[
			string,
			contract.Where,
		](testSchema.Email),
	}

	singleGlobalField := []contract.Aip160Field[contract.Where]{
		fields.NewStringField[
			string,
			contract.Where,
		](testSchema.Email),
	}

	mapColumnNameToAip160Field := map[string]contract.Aip160Field[contract.Where]{
		"id": fields.NewIntegerField[
			int64,
			contract.Where,
		](testSchema.ID),
		"name": fields.NewStringField[
			string,
			contract.Where,
		](testSchema.Name),
		"email": fields.NewStringField[
			string,
			contract.Where,
		](testSchema.Email),
		"price": fields.NewDecimalField[
			pgtype.Numeric,
			contract.Where,
		](dummyDecimalSubject{}),
	}

	successTests := []struct {
		name             string
		filter           string
		globals          []contract.Aip160Field[contract.Where]
		expectedSql      string
		expectedBindings []any
	}{
		{
			name:        "Empty string",
			filter:      "",
			globals:     globalFields,
			expectedSql: `SELECT "id", "email" FROM "public"."users"`,
		},
		{
			name:        "Whitespace string",
			filter:      "   ",
			globals:     globalFields,
			expectedSql: `SELECT "id", "email" FROM "public"."users"`,
		},
		{
			name:             "Simple equality numeric",
			filter:           "id = 10",
			globals:          globalFields,
			expectedSql:      `SELECT "id", "email" FROM "public"."users" WHERE "id" = $1`,
			expectedBindings: []any{int64(10)},
		},
		{
			name:             "Simple equality string",
			filter:           `email = "p1@example.com"`,
			globals:          globalFields,
			expectedSql:      `SELECT "id", "email" FROM "public"."users" WHERE "email" = $1`,
			expectedBindings: []any{"p1@example.com"},
		},
		{
			name:             "String has operator",
			filter:           `email : "p1@example.com"`,
			globals:          globalFields,
			expectedSql:      `SELECT "id", "email" FROM "public"."users" WHERE "email" ILIKE $1`,
			expectedBindings: []any{"%p1@example.com%"},
		},
		{
			name:             "String has operator with wildcard escaping",
			filter:           `email : "user_1%test"`,
			globals:          globalFields,
			expectedSql:      `SELECT "id", "email" FROM "public"."users" WHERE "email" ILIKE $1`,
			expectedBindings: []any{`%user\_1\%test%`},
		},
		{
			name:             "Single global field search",
			filter:           `"alice@example.com"`,
			globals:          singleGlobalField,
			expectedSql:      `SELECT "id", "email" FROM "public"."users" WHERE "email" ILIKE $1`,
			expectedBindings: []any{"%alice@example.com%"},
		},
		{
			name:             "Multiple global fields search with wildcard escaping",
			filter:           `"alice_1%example"`,
			globals:          globalFields,
			expectedSql:      `SELECT "id", "email" FROM "public"."users" WHERE ("name" ILIKE $1 OR "email" ILIKE $2)`,
			expectedBindings: []any{`%alice\_1\%example%`, `%alice\_1\%example%`},
		},
		{
			name:             "Multiple global fields search",
			filter:           `"alice@example.com"`,
			globals:          globalFields,
			expectedSql:      `SELECT "id", "email" FROM "public"."users" WHERE ("name" ILIKE $1 OR "email" ILIKE $2)`,
			expectedBindings: []any{"%alice@example.com%", "%alice@example.com%"},
		},
		{
			name:        "Field filter AND global search",
			filter:      `id = 10 AND "alice@example.com"`,
			globals:     globalFields,
			expectedSql: `SELECT "id", "email" FROM "public"."users" WHERE (("name" ILIKE $1 OR "email" ILIKE $2) AND "id" = $3)`,
			expectedBindings: []any{
				"%alice@example.com%",
				"%alice@example.com%",
				int64(10),
			},
		},
		{
			name:             "Negated global search",
			filter:           `NOT "alice@example.com"`,
			globals:          globalFields,
			expectedSql:      `SELECT "id", "email" FROM "public"."users" WHERE NOT (("name" ILIKE $1 OR "email" ILIKE $2))`,
			expectedBindings: []any{"%alice@example.com%", "%alice@example.com%"},
		},
		{
			name:        "Compound AND",
			filter:      `id = 10 AND email = "p1@example.com"`,
			globals:     globalFields,
			expectedSql: `SELECT "id", "email" FROM "public"."users" WHERE ("email" = $1 AND "id" = $2)`,
		},
		{
			name:        "Compound OR",
			filter:      `id = 10 OR email = "p1@example.com"`,
			globals:     globalFields,
			expectedSql: `SELECT "id", "email" FROM "public"."users" WHERE ("email" = $1 OR "id" = $2)`,
		},
		{
			name:        "Negation",
			filter:      `NOT id = 10`,
			globals:     globalFields,
			expectedSql: `SELECT "id", "email" FROM "public"."users" WHERE NOT ("id" = $1)`,
		},
		{
			name:        "Complex nested logic",
			filter:      `(id = 10 OR email = "p1@example.com") AND id < 20`,
			globals:     globalFields,
			expectedSql: `SELECT "id", "email" FROM "public"."users" WHERE ("id" < $1 AND ("email" = $2 OR "id" = $3))`,
		},
		{
			name:        "Exact decimal comparison Gt",
			filter:      "price > 99.99",
			globals:     globalFields,
			expectedSql: `SELECT "id", "email" FROM "public"."users" WHERE "price" > $1`,
		},
		{
			name:        "Exact decimal comparison Eq",
			filter:      "price = 10.5",
			globals:     globalFields,
			expectedSql: `SELECT "id", "email" FROM "public"."users" WHERE "price" = $1`,
		},
	}

	errorTests := []struct {
		name          string
		filter        string
		globals       []contract.Aip160Field[contract.Where]
		expectedError string
	}{
		{
			name:          "Unsupported column",
			filter:        "password = 123",
			globals:       globalFields,
			expectedError: "filter field \"password\" not supported",
		},
		{
			name:          "Unsupported operator for type",
			filter:        "id : 10",
			globals:       globalFields,
			expectedError: "does not support operator",
		},
		{
			name:          "Syntax error",
			filter:        "id == 10",
			globals:       globalFields,
			expectedError: "failed to parse filter",
		},
		{
			name:          "Unquoted global search error",
			filter:        "abc",
			globals:       globalFields,
			expectedError: "expected double-quoted string literal",
		},
		{
			name:          "Unquoted dotted global search error",
			filter:        `id = 10 AND alice@example.com`,
			globals:       globalFields,
			expectedError: "expected double-quoted string literal",
		},
		{
			name:          "Quoted global with field traversal error",
			filter:        `"example".com`,
			globals:       globalFields,
			expectedError: "field navigation not supported",
		},
		{
			name:          "Global search when globalFields is empty",
			filter:        `"alice@example.com"`,
			globals:       nil,
			expectedError: "global filter expressions are not supported",
		},
		{
			name:   "Global search with non-string field in globalFields",
			filter: `"alice@example.com"`,
			globals: []contract.Aip160Field[contract.Where]{
				fields.NewIntegerField[
					int64,
					contract.Where,
				](testSchema.ID),
			},
			expectedError: "failed to build global condition",
		},
		{
			name:   "Global search build condition error",
			filter: `"alice@example.com"`,
			globals: []contract.Aip160Field[contract.Where]{
				fields.NewRelatedField[contract.Where](
					fields.NewStringField[
						string,
						contract.Where,
					](testSchema.Email),
					func(
						_ contract.Where,
					) (contract.Where, error) {
						return nil, errors.New("related mapper error")
					},
				),
			},
			expectedError: "failed to build global condition",
		},
		{
			name:          "Coercion error",
			filter:        `id = "abc"`,
			globals:       globalFields,
			expectedError: "failed to build condition",
		},
	}

	for _, tc := range successTests {
		t.Run(tc.name, func(t *testing.T) {
			qb := NewQueryBuilder[testModel, testMutator](
				&mockDb{},
				g,
				testTable,
				testModelHydrate,
				testMutatorDehydrate,
			)

			res, err := qb.WhereAip160(
				tc.filter,
				tc.globals,
				mapColumnNameToAip160Field,
			)
			require.NoError(t, err)
			assert.NotNil(t, res)

			sql, bindings := g.CompileSelect(qb)
			assert.Equal(t, tc.expectedSql, sql)
			if tc.expectedBindings != nil {
				assert.Equal(t, tc.expectedBindings, bindings)
			}
		})
	}

	for _, tc := range errorTests {
		t.Run(tc.name, func(t *testing.T) {
			qb := NewQueryBuilder[testModel, testMutator](
				&mockDb{},
				g,
				testTable,
				testModelHydrate,
				testMutatorDehydrate,
			)

			res, err := qb.WhereAip160(
				tc.filter,
				tc.globals,
				mapColumnNameToAip160Field,
			)
			require.Error(t, err)
			assert.Nil(t, res)
			assert.Contains(t, err.Error(), tc.expectedError)
		})
	}
}

// Test_QueryBuilder_Getters tests all basic getters of QueryBuilder.
func Test_QueryBuilder_Getters(t *testing.T) {
	qb := NewQueryBuilder[testModel, testMutator](
		&mockDb{},
		grammar.NewPostgresGrammar(),
		testTable,
		testModelHydrate,
		testMutatorDehydrate,
	)

	assert.Equal(t, "public", qb.GetSchemaName())
	assert.Equal(t, "users", qb.GetTableName())
	assert.Equal(t, []string{"id", "email"}, qb.GetSelectedColumns())
	assert.False(t, qb.IsDistinct())
	assert.Nil(t, qb.GetAggregate())
	assert.Empty(t, qb.GetWheres())
	assert.Empty(t, qb.GetOrders())
	assert.Empty(t, qb.GetGroups())
	assert.Empty(t, qb.GetHavings())

	lim, limOk := qb.GetLimit()
	assert.False(t, limOk)
	assert.Equal(t, uint64(0), lim)

	off, offOk := qb.GetOffset()
	assert.False(t, offOk)
	assert.Equal(t, uint64(0), off)

	qb.Limit(10)
	lim, limOk = qb.GetLimit()
	assert.True(t, limOk)
	assert.Equal(t, uint64(10), lim)

	qb.Offset(5)
	off, offOk = qb.GetOffset()
	assert.True(t, offOk)
	assert.Equal(t, uint64(5), off)
}

// Test_QueryBuilder_With tests the With method.
func Test_QueryBuilder_With(t *testing.T) {
	qb := NewQueryBuilder[testModel, testMutator](
		&mockDb{},
		grammar.NewPostgresGrammar(),
		testTable,
		testModelHydrate,
		testMutatorDehydrate,
	)
	rel := mockRelation{}
	res := qb.With(rel)
	assert.NotNil(t, res)
	assert.Len(t, res.relations, 1)
}

// Test_QueryBuilder_Fluent tests fluent API methods.
func Test_QueryBuilder_Fluent(t *testing.T) {
	qb := NewQueryBuilder[testModel, testMutator](
		&mockDb{},
		grammar.NewPostgresGrammar(),
		testTable,
		testModelHydrate,
		testMutatorDehydrate,
	)

	qb2 := qb.Distinct()
	assert.True(t, qb2.IsDistinct())

	qb3 := qb.GroupBy("email", "id")
	assert.Equal(t, []string{"email", "id"}, qb3.GetGroups())

	qb4 := qb.Having(testSchema.ID.Gt(10))
	assert.Len(t, qb4.GetHavings(), 1)
}

// Test_QueryBuilder_OrderBy tests the OrderBy method.
func Test_QueryBuilder_OrderBy(t *testing.T) {
	qb := NewQueryBuilder[testModel, testMutator](
		&mockDb{},
		grammar.NewPostgresGrammar(),
		testTable,
		testModelHydrate,
		testMutatorDehydrate,
	)
	o := order.ColumnOrder{Column: "id", Direction: contract.SortAsc}
	qb.OrderBy(o)
	assert.Len(t, qb.GetOrders(), 1)
}

// Test_QueryBuilder_First tests the First method.
func Test_QueryBuilder_First(t *testing.T) {
	ctx := context.Background()
	compiler := grammar.NewPostgresGrammar()

	// Case 1: Success
	mRows := &mockRows{
		cols: []string{"id", "email"},
		records: [][]any{
			{int64(42), "first@example.com"},
		},
	}
	db := &mockDb{queryRows: mRows}
	qb := NewQueryBuilder[testModel, testMutator](
		db,
		compiler,
		testTable,
		testModelHydrate,
		testMutatorDehydrate,
	)
	res, err := qb.First(ctx)
	require.NoError(t, err)
	assert.Equal(t, int64(42), res.ID)
	assert.Equal(t, "first@example.com", res.Email)

	// Case 2: No records found
	mRowsEmpty := &mockRows{
		cols:    []string{"id", "email"},
		records: [][]any{},
	}
	dbEmpty := &mockDb{queryRows: mRowsEmpty}
	qbEmpty := NewQueryBuilder[testModel, testMutator](
		dbEmpty,
		compiler,
		testTable,
		testModelHydrate,
		testMutatorDehydrate,
	)
	_, err = qbEmpty.First(ctx)
	require.Error(t, err)
	assert.True(t, errors.Is(err, pgx.ErrNoRows))

	// Case 3: DB error
	dbErr := &mockDb{queryErr: errors.New("db select error")}
	qbErr := NewQueryBuilder[testModel, testMutator](
		dbErr,
		compiler,
		testTable,
		testModelHydrate,
		testMutatorDehydrate,
	)
	_, errDb := qbErr.First(ctx)
	require.Error(t, errDb)
	assert.Contains(t, errDb.Error(), "db select error")
}

// Test_QueryBuilder_MutatorToColumnValues tests the mutatorToColumnValues.
func Test_QueryBuilder_MutatorToColumnValues(t *testing.T) {
	qb := NewQueryBuilder[testModel, testMutator](
		&mockDb{},
		grammar.NewPostgresGrammar(),
		testTable,
		testModelHydrate,
		testMutatorDehydrate,
	)
	emailStr := "test@email.com"
	mut := testMutator{
		Email: &emailStr,
	}
	vals := qb.mutatorToColumnValues(&mut)
	require.Len(t, vals, 1)
	assert.Equal(t, "email", vals[0].Column)
	assert.Equal(t, "test@email.com", vals[0].Value)
}

// Test_QueryBuilder_Insert tests Insert and InsertMany.
func Test_QueryBuilder_Insert(t *testing.T) {
	ctx := context.Background()
	compiler := grammar.NewPostgresGrammar()

	// Case 1: Insert Success (1 row inserted)
	db := &mockDb{execResult: pgconn.NewCommandTag("INSERT 0 1")}
	qb := NewQueryBuilder[testModel, testMutator](
		db,
		compiler,
		testTable,
		testModelHydrate,
		testMutatorDehydrate,
	)
	idVal := int64(10)
	emailVal := "test@test.com"
	mut := testMutator{
		ID:    &idVal,
		Email: &emailVal,
	}
	inserted, err := qb.Insert(ctx, mut)
	require.NoError(t, err)
	assert.True(t, inserted)

	// Case 2: Insert Skipped (0 rows inserted, e.g. ON CONFLICT DO NOTHING)
	dbSkipped := &mockDb{execResult: pgconn.NewCommandTag("INSERT 0 0")}
	qbSkipped := NewQueryBuilder[testModel, testMutator](
		dbSkipped,
		compiler,
		testTable,
		testModelHydrate,
		testMutatorDehydrate,
	)
	inserted, err = qbSkipped.Insert(ctx, mut)
	require.NoError(t, err)
	assert.False(t, inserted)

	// Case 3: Insert Error
	dbErr := &mockDb{execErr: errors.New("exec fail")}
	qbErr := NewQueryBuilder[testModel, testMutator](
		dbErr,
		compiler,
		testTable,
		testModelHydrate,
		testMutatorDehydrate,
	)
	inserted, errErr := qbErr.Insert(ctx, mut)
	require.Error(t, errErr)
	assert.False(t, inserted)
	assert.Contains(t, errErr.Error(), "exec fail")

	// Case 4: InsertMany Success
	dbMany := &mockDb{execResult: pgconn.NewCommandTag("INSERT 0 2")}
	qbMany := NewQueryBuilder[testModel, testMutator](
		dbMany,
		compiler,
		testTable,
		testModelHydrate,
		testMutatorDehydrate,
	)
	affected, err := qbMany.InsertMany(ctx, []testMutator{mut, mut})
	require.NoError(t, err)
	assert.Equal(t, int64(2), affected)

	// Case 5: InsertMany Empty
	affectedEmpty, err := qbMany.InsertMany(ctx, nil)
	require.NoError(t, err)
	assert.Equal(t, int64(0), affectedEmpty)
}

// Test_QueryBuilder_OnConflict tests OnConflictUpdate and OnConflictDoNothing.
func Test_QueryBuilder_OnConflict(t *testing.T) {
	ctx := context.Background()
	compiler := grammar.NewPostgresGrammar()

	// Case 1: OnConflictUpdate Success (single and multiple conflict columns)
	db := &mockDb{execResult: pgconn.NewCommandTag("INSERT 0 1")}
	qb := NewQueryBuilder[testModel, testMutator](
		db,
		compiler,
		testTable,
		testModelHydrate,
		testMutatorDehydrate,
	)
	idVal := int64(10)
	mut := testMutator{
		ID: &idVal,
	}
	emailVal := "updated@example.com"
	mutUpsert := testMutator{
		Email: &emailVal,
	}

	qbUpdate := qb.Clone().OnConflictUpdate(
		testSchema.ID,
		mutUpsert,
	)
	require.Equal(
		t,
		[]string{"id"},
		qbUpdate.GetOnConflict().ConflictColumns,
	)
	require.Equal(
		t,
		[]string{"email"},
		qbUpdate.GetOnConflict().UpdateColumns,
	)
	inserted, err := qbUpdate.Insert(ctx, mut)
	require.NoError(t, err)
	assert.True(t, inserted)

	qbMultiUpdate := qb.Clone().OnConflictUpdate(
		testSchema.ID,
		mutUpsert,
		testSchema.Email,
	)
	require.Equal(
		t,
		[]string{"id", "email"},
		qbMultiUpdate.GetOnConflict().ConflictColumns,
	)
	inserted, err = qbMultiUpdate.Insert(ctx, mut)
	require.NoError(t, err)
	assert.True(t, inserted)

	// Case 2: OnConflictDoNothing with single and multiple conflict columns
	qbDoNothing := qb.Clone().OnConflictDoNothing(
		testSchema.ID,
	)
	require.Equal(
		t,
		[]string{"id"},
		qbDoNothing.GetOnConflict().ConflictColumns,
	)
	inserted, err = qbDoNothing.Insert(ctx, mut)
	require.NoError(t, err)
	assert.True(t, inserted)

	qbMultiDoNothing := qb.Clone().OnConflictDoNothing(
		testSchema.ID,
		testSchema.Email,
	)
	require.Equal(
		t,
		[]string{"id", "email"},
		qbMultiDoNothing.GetOnConflict().ConflictColumns,
	)
	inserted, err = qbMultiDoNothing.Insert(ctx, mut)
	require.NoError(t, err)
	assert.True(t, inserted)

	// Targetless DO NOTHING
	qbTargetlessDoNothing := qb.Clone().OnConflictDoNothing()
	require.Empty(
		t,
		qbTargetlessDoNothing.GetOnConflict().ConflictColumns,
	)
	assert.Equal(
		t,
		contract.OnConflictDoNothing,
		qbTargetlessDoNothing.GetOnConflict().Action,
	)
	inserted, err = qbTargetlessDoNothing.Insert(ctx, mut)
	require.NoError(t, err)
	assert.True(t, inserted)

	// Case 3: OnConflictDoNothing skipped (0 rows inserted)
	dbDoNothingZero := &mockDb{execResult: pgconn.NewCommandTag("INSERT 0 0")}
	qbDoNothingZero := NewQueryBuilder[testModel, testMutator](
		dbDoNothingZero,
		compiler,
		testTable,
		testModelHydrate,
		testMutatorDehydrate,
	).OnConflictDoNothing(testSchema.ID)
	inserted, err = qbDoNothingZero.Insert(ctx, mut)
	require.NoError(t, err)
	assert.False(t, inserted)

	// Case 4: Error during Insert with OnConflict
	dbErr := &mockDb{execErr: errors.New("exec conflict fail")}
	qbErr := NewQueryBuilder[testModel, testMutator](
		dbErr,
		compiler,
		testTable,
		testModelHydrate,
		testMutatorDehydrate,
	)
	inserted, err = qbErr.OnConflictDoNothing(testSchema.ID).Insert(ctx, mut)
	require.Error(t, err)
	assert.False(t, inserted)
	assert.Contains(t, err.Error(), "exec conflict fail")
}

// Test_QueryBuilder_UpdateAndDelete tests Update, UpdateMany, and Delete.
func Test_QueryBuilder_UpdateAndDelete(t *testing.T) {
	ctx := context.Background()
	compiler := grammar.NewPostgresGrammar()

	// 1. Update Success (exactly 1 row)
	mTx := &mockTx{}
	db := &mockDb{
		execResult: pgconn.NewCommandTag("UPDATE 1"),
		mockTx:     mTx,
	}
	mTx.db = db
	qb := NewQueryBuilder[testModel, testMutator](
		db,
		compiler,
		testTable,
		testModelHydrate,
		testMutatorDehydrate,
	)
	idVal := int64(20)
	emailVal := "update@test.com"
	mut := testMutator{
		ID:    &idVal,
		Email: &emailVal,
	}
	err := qb.Update(ctx, mut)
	require.NoError(t, err)
	assert.True(t, mTx.committed)

	// 2. Update Zero Rows -> returns pgx.ErrNoRows
	dbZero := &mockDb{execResult: pgconn.NewCommandTag("UPDATE 0")}
	qbZero := NewQueryBuilder[testModel, testMutator](
		dbZero,
		compiler,
		testTable,
		testModelHydrate,
		testMutatorDehydrate,
	)
	err = qbZero.Update(ctx, mut)
	require.Error(t, err)
	assert.True(t, errors.Is(err, pgx.ErrNoRows))

	// 3. Update Multiple Rows -> rolls back and returns error
	mTxMulti := &mockTx{}
	dbMulti := &mockDb{
		execResult: pgconn.NewCommandTag("UPDATE 2"),
		mockTx:     mTxMulti,
	}
	mTxMulti.db = dbMulti
	qbMulti := NewQueryBuilder[testModel, testMutator](
		dbMulti,
		compiler,
		testTable,
		testModelHydrate,
		testMutatorDehydrate,
	)
	err = qbMulti.Update(ctx, mut)
	require.Error(t, err)
	assert.True(t, errors.Is(err, contract.ErrMultipleRowsAffected))
	assert.True(t, mTxMulti.rolledBack)

	// 4. Update Execution Error
	dbErr := &mockDb{execErr: errors.New("update failed")}
	qbErr := NewQueryBuilder[testModel, testMutator](
		dbErr,
		compiler,
		testTable,
		testModelHydrate,
		testMutatorDehydrate,
	)
	err = qbErr.Update(ctx, mut)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "update failed")

	// 5. Update Begin Error
	dbBeginErr := &mockDb{err: errors.New("tx begin fail")}
	qbBeginErr := NewQueryBuilder[testModel, testMutator](
		dbBeginErr,
		compiler,
		testTable,
		testModelHydrate,
		testMutatorDehydrate,
	)
	err = qbBeginErr.Update(ctx, mut)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "failed to begin update transaction")

	// 6. Update Commit Error
	mTxCommitErr := &mockTx{err: errors.New("tx commit fail")}
	dbCommitErr := &mockDb{
		execResult: pgconn.NewCommandTag("UPDATE 1"),
		mockTx:     mTxCommitErr,
	}
	mTxCommitErr.db = dbCommitErr
	qbCommitErr := NewQueryBuilder[testModel, testMutator](
		dbCommitErr,
		compiler,
		testTable,
		testModelHydrate,
		testMutatorDehydrate,
	)
	err = qbCommitErr.Update(ctx, mut)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "failed committing update transaction")

	// 7. Update Empty Mutator Error (does not begin transaction)
	dbEmptyMut := &mockDb{err: errors.New("should not begin tx")}
	qbEmptyMut := NewQueryBuilder[testModel, testMutator](
		dbEmptyMut,
		compiler,
		testTable,
		testModelHydrate,
		testMutatorDehydrate,
	)
	err = qbEmptyMut.Update(ctx, testMutator{})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "update mutator has no fields set")

	// 8. UpdateMany Success
	err = qb.UpdateMany(ctx, mut)
	require.NoError(t, err)

	// 9. UpdateMany Error
	dbManyErr := &mockDb{execErr: errors.New("bulk update failed")}
	qbManyErr := NewQueryBuilder[testModel, testMutator](
		dbManyErr,
		compiler,
		testTable,
		testModelHydrate,
		testMutatorDehydrate,
	)
	err = qbManyErr.UpdateMany(ctx, mut)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "bulk update failed")

	// 10. Delete Success
	err = qb.Delete(ctx)
	require.NoError(t, err)

	// 11. Delete Error
	dbErrDel := &mockDb{execErr: errors.New("delete failed")}
	qbErrDel := NewQueryBuilder[testModel, testMutator](
		dbErrDel,
		compiler,
		testTable,
		testModelHydrate,
		testMutatorDehydrate,
	)
	err = qbErrDel.Delete(ctx)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "delete failed")
}

// Test_QueryBuilder_InsertReturning tests InsertReturning methods.
func Test_QueryBuilder_InsertReturning(t *testing.T) {
	ctx := context.Background()
	compiler := grammar.NewPostgresGrammar()

	// Case 1: Success
	mRows := &mockRows{
		cols: []string{"id", "email"},
		records: [][]any{
			{int64(10), "insert@test.com"},
		},
	}
	db := &mockDb{queryRows: mRows}
	qb := NewQueryBuilder[testModel, testMutator](
		db,
		compiler,
		testTable,
		testModelHydrate,
		testMutatorDehydrate,
	)
	idVal := int64(10)
	mut := testMutator{ID: &idVal}
	res, err := qb.InsertReturning(ctx, mut)
	require.NoError(t, err)
	assert.Equal(t, int64(10), res.ID)
	assert.Equal(t, "insert@test.com", res.Email)

	// Case 2: Empty return
	mRowsEmpty := &mockRows{
		cols:    []string{"id", "email"},
		records: [][]any{},
	}
	dbEmpty := &mockDb{queryRows: mRowsEmpty}
	qbEmpty := NewQueryBuilder[testModel, testMutator](
		dbEmpty,
		compiler,
		testTable,
		testModelHydrate,
		testMutatorDehydrate,
	)
	_, err = qbEmpty.InsertReturning(ctx, mut)
	require.Error(t, err)
	assert.True(t, errors.Is(err, pgx.ErrNoRows))

	// Case 3: DB Query error
	dbErr := &mockDb{queryErr: errors.New("query error")}
	qbErr := NewQueryBuilder[testModel, testMutator](
		dbErr,
		compiler,
		testTable,
		testModelHydrate,
		testMutatorDehydrate,
	)
	_, errQuery := qbErr.InsertReturning(ctx, mut)
	require.Error(t, errQuery)
	assert.Contains(t, errQuery.Error(), "query error")

	// Case 4: Scan error
	mRowsScanErr := &mockRows{
		cols: []string{"id", "email"},
		records: [][]any{
			{"not-an-int", "test@test.com"},
		},
	}
	dbScanErr := &mockDb{queryRows: mRowsScanErr}
	qbScanErr := NewQueryBuilder[testModel, testMutator](
		dbScanErr,
		compiler,
		testTable,
		testModelHydrate,
		testMutatorDehydrate,
	)
	_, errScan := qbScanErr.InsertReturning(ctx, mut)
	require.Error(t, errScan)
}

// Test_QueryBuilder_OnConflictReturning tests OnConflict with returning.
func Test_QueryBuilder_OnConflictReturning(t *testing.T) {
	ctx := context.Background()
	compiler := grammar.NewPostgresGrammar()

	// Case 1: Success
	mRows := &mockRows{
		cols: []string{"id", "email"},
		records: [][]any{
			{int64(10), "upsert@test.com"},
		},
	}
	db := &mockDb{queryRows: mRows}
	qb := NewQueryBuilder[testModel, testMutator](
		db,
		compiler,
		testTable,
		testModelHydrate,
		testMutatorDehydrate,
	)
	idVal := int64(10)
	mut := testMutator{ID: &idVal}
	res, err := qb.OnConflictUpdate(
		testSchema.ID,
		mut,
	).InsertReturning(ctx, mut)
	require.NoError(t, err)
	assert.Equal(t, int64(10), res.ID)
	assert.Equal(t, "upsert@test.com", res.Email)

	// Case 2: Empty return
	mRowsEmpty := &mockRows{
		cols:    []string{"id", "email"},
		records: [][]any{},
	}
	dbEmpty := &mockDb{queryRows: mRowsEmpty}
	qbEmpty := NewQueryBuilder[testModel, testMutator](
		dbEmpty,
		compiler,
		testTable,
		testModelHydrate,
		testMutatorDehydrate,
	)
	_, err = qbEmpty.OnConflictDoNothing(
		testSchema.ID,
	).InsertReturning(ctx, mut)
	require.Error(t, err)
	assert.True(t, errors.Is(err, pgx.ErrNoRows))
}

// Test_QueryBuilder_UpdateReturning tests UpdateReturning and
// UpdateManyReturning.
func Test_QueryBuilder_UpdateReturning(t *testing.T) {
	ctx := context.Background()
	compiler := grammar.NewPostgresGrammar()

	// Case 1: Success (exactly 1 row returned)
	mTx := &mockTx{}
	mRows := &mockRows{
		cols: []string{"id", "email"},
		records: [][]any{
			{int64(10), "update@test.com"},
		},
	}
	db := &mockDb{
		queryRows: mRows,
		mockTx:    mTx,
	}
	mTx.db = db
	qb := NewQueryBuilder[testModel, testMutator](
		db,
		compiler,
		testTable,
		testModelHydrate,
		testMutatorDehydrate,
	)
	idVal := int64(10)
	mut := testMutator{ID: &idVal}
	res, err := qb.UpdateReturning(ctx, mut)
	require.NoError(t, err)
	assert.Equal(t, int64(10), res.ID)
	assert.Equal(t, "update@test.com", res.Email)
	assert.True(t, mTx.committed)

	// Case 2: Zero rows -> pgx.ErrNoRows
	mRowsEmpty := &mockRows{
		cols:    []string{"id", "email"},
		records: [][]any{},
	}
	dbEmpty := &mockDb{queryRows: mRowsEmpty}
	qbEmpty := NewQueryBuilder[testModel, testMutator](
		dbEmpty,
		compiler,
		testTable,
		testModelHydrate,
		testMutatorDehydrate,
	)
	_, err = qbEmpty.UpdateReturning(ctx, mut)
	require.Error(t, err)
	assert.True(t, errors.Is(err, pgx.ErrNoRows))

	// Case 3: Multiple rows -> rolls back and returns error
	mTxMulti := &mockTx{}
	mRowsMulti := &mockRows{
		cols: []string{"id", "email"},
		records: [][]any{
			{int64(10), "u1@test.com"},
			{int64(11), "u2@test.com"},
		},
	}
	dbMulti := &mockDb{
		queryRows: mRowsMulti,
		mockTx:    mTxMulti,
	}
	mTxMulti.db = dbMulti
	qbMulti := NewQueryBuilder[testModel, testMutator](
		dbMulti,
		compiler,
		testTable,
		testModelHydrate,
		testMutatorDehydrate,
	)
	_, err = qbMulti.UpdateReturning(ctx, mut)
	require.Error(t, err)
	assert.True(t, errors.Is(err, contract.ErrMultipleRowsAffected))
	assert.True(t, mTxMulti.rolledBack)

	// Case 4: Begin error
	dbBeginErr := &mockDb{err: errors.New("begin fail")}
	qbBeginErr := NewQueryBuilder[testModel, testMutator](
		dbBeginErr,
		compiler,
		testTable,
		testModelHydrate,
		testMutatorDehydrate,
	)
	_, err = qbBeginErr.UpdateReturning(ctx, mut)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "failed to begin update transaction")

	// Case 5: Commit error
	mRowsCommit := &mockRows{
		cols: []string{"id", "email"},
		records: [][]any{
			{int64(10), "update@test.com"},
		},
	}
	mTxCommitErr := &mockTx{err: errors.New("commit fail")}
	dbCommitErr := &mockDb{
		queryRows: mRowsCommit,
		mockTx:    mTxCommitErr,
	}
	mTxCommitErr.db = dbCommitErr
	qbCommitErr := NewQueryBuilder[testModel, testMutator](
		dbCommitErr,
		compiler,
		testTable,
		testModelHydrate,
		testMutatorDehydrate,
	)
	_, err = qbCommitErr.UpdateReturning(ctx, mut)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "failed committing update transaction")

	// Case 6: UpdateManyReturning Success
	mRowsMany := &mockRows{
		cols: []string{"id", "email"},
		records: [][]any{
			{int64(10), "update@test.com"},
		},
	}
	dbMany := &mockDb{queryRows: mRowsMany}
	qbMany := NewQueryBuilder[testModel, testMutator](
		dbMany,
		compiler,
		testTable,
		testModelHydrate,
		testMutatorDehydrate,
	)
	resMany, errMany := qbMany.UpdateManyReturning(ctx, mut)
	require.NoError(t, errMany)
	require.Len(t, resMany, 1)
	assert.Equal(t, int64(10), resMany[0].ID)

	// Case 7: DB Query error
	dbErr := &mockDb{queryErr: errors.New("update query error")}
	qbErr := NewQueryBuilder[testModel, testMutator](
		dbErr,
		compiler,
		testTable,
		testModelHydrate,
		testMutatorDehydrate,
	)
	_, err = qbErr.UpdateReturning(ctx, mut)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "update query error")

	// Case 8: Scan error
	mRowsScanErr := &mockRows{
		cols: []string{"id", "email"},
		records: [][]any{
			{"not-an-int", "test@test.com"},
		},
	}
	dbScanErr := &mockDb{queryRows: mRowsScanErr}
	qbScanErr := NewQueryBuilder[testModel, testMutator](
		dbScanErr,
		compiler,
		testTable,
		testModelHydrate,
		testMutatorDehydrate,
	)
	_, err = qbScanErr.UpdateReturning(ctx, mut)
	require.Error(t, err)

	// Case 9: UpdateManyReturning Query error
	_, err = qbErr.UpdateManyReturning(ctx, mut)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "update query error")

	// Case 10: UpdateManyReturning Scan error
	mRowsManyScanErr := &mockRows{
		cols: []string{"id", "email"},
		records: [][]any{
			{"not-an-int", "test@test.com"},
		},
	}
	dbManyScanErr := &mockDb{queryRows: mRowsManyScanErr}
	qbManyScanErr := NewQueryBuilder[testModel, testMutator](
		dbManyScanErr,
		compiler,
		testTable,
		testModelHydrate,
		testMutatorDehydrate,
	)
	_, err = qbManyScanErr.UpdateManyReturning(ctx, mut)
	require.Error(t, err)

	// Case 11: UpdateReturning Empty Mutator Error (does not begin transaction)
	dbEmptyMutRet := &mockDb{err: errors.New("should not begin tx")}
	qbEmptyMut := NewQueryBuilder[testModel, testMutator](
		dbEmptyMutRet,
		compiler,
		testTable,
		testModelHydrate,
		testMutatorDehydrate,
	)
	_, err = qbEmptyMut.UpdateReturning(ctx, testMutator{})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "update mutator has no fields set")

	// Case 12: UpdateManyReturning Empty Mutator Error
	_, err = qbEmptyMut.UpdateManyReturning(ctx, testMutator{})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "update mutator has no fields set")
}

// Test_QueryBuilder_Clone_OnConflict tests that Clone performs a deep copy
// of the onConflict metadata.
func Test_QueryBuilder_Clone_OnConflict(t *testing.T) {
	db := &mockDb{}
	compiler := grammar.NewPostgresGrammar()
	qb := NewQueryBuilder[testModel, testMutator](
		db,
		compiler,
		testTable,
		testModelHydrate,
		testMutatorDehydrate,
	)
	emailVal := "email@test.com"
	qb.OnConflictUpdate(testSchema.ID, testMutator{Email: &emailVal})
	cloned := qb.Clone()

	require.NotNil(t, cloned.GetOnConflict())
	assert.Equal(t, qb.GetOnConflict().Action, cloned.GetOnConflict().Action)
	assert.Equal(
		t,
		qb.GetOnConflict().ConflictColumns,
		cloned.GetOnConflict().ConflictColumns,
	)

	// Mutate clone and assert original is unaffected
	cloned.OnConflictDoNothing(testSchema.Email)
	assert.Equal(
		t,
		contract.OnConflictDoUpdate,
		qb.GetOnConflict().Action,
	)
	assert.Equal(
		t,
		contract.OnConflictDoNothing,
		cloned.GetOnConflict().Action,
	)
}

// Test_QueryBuilder_DeleteReturning tests DeleteReturning method.
func Test_QueryBuilder_DeleteReturning(t *testing.T) {
	ctx := context.Background()
	compiler := grammar.NewPostgresGrammar()

	// Case 1: Success
	mRows := &mockRows{
		cols: []string{"id", "email"},
		records: [][]any{
			{int64(10), "delete@test.com"},
		},
	}
	db := &mockDb{queryRows: mRows}
	qb := NewQueryBuilder[testModel, testMutator](
		db,
		compiler,
		testTable,
		testModelHydrate,
		testMutatorDehydrate,
	)
	res, err := qb.DeleteReturning(ctx)
	require.NoError(t, err)
	require.Len(t, res, 1)
	assert.Equal(t, int64(10), res[0].ID)
	assert.Equal(t, "delete@test.com", res[0].Email)

	// Case 2: DB Query error
	dbErr := &mockDb{queryErr: errors.New("delete query error")}
	qbErr := NewQueryBuilder[testModel, testMutator](
		dbErr,
		compiler,
		testTable,
		testModelHydrate,
		testMutatorDehydrate,
	)
	_, errQuery := qbErr.DeleteReturning(ctx)
	require.Error(t, errQuery)
	assert.Contains(t, errQuery.Error(), "delete query error")

	// Case 3: Scan error
	mRowsScanErr := &mockRows{
		cols: []string{"id", "email"},
		records: [][]any{
			{"not-an-int", "test@test.com"},
		},
	}
	dbScanErr := &mockDb{queryRows: mRowsScanErr}
	qbScanErr := NewQueryBuilder[testModel, testMutator](
		dbScanErr,
		compiler,
		testTable,
		testModelHydrate,
		testMutatorDehydrate,
	)
	_, errScan := qbScanErr.DeleteReturning(ctx)
	require.Error(t, errScan)
}

// Test_QueryBuilder_PaginateWithCount tests PaginateWithCount method.
func Test_QueryBuilder_PaginateWithCount(t *testing.T) {
	ctx := context.Background()
	compiler := grammar.NewPostgresGrammar()

	// Case 1: Success
	db := &mockDb{
		queryRowValue: &mockRow{value: 100},
		queryRows: &mockRows{
			cols: []string{"id", "email"},
			records: [][]any{
				{int64(10), "p1@example.com"},
			},
		},
	}
	qb := NewQueryBuilder[testModel, testMutator](
		db,
		compiler,
		testTable,
		testModelHydrate,
		testMutatorDehydrate,
	)
	res, err := qb.PaginateWithCount(ctx, 10, 0)
	require.NoError(t, err)
	assert.Equal(t, int64(100), res.TotalCount)
	require.Len(t, res.Items, 1)
	assert.Equal(t, int64(10), res.Items[0].ID)

	// Case 2: Count Query error
	dbErrCount := &mockDb{
		queryRowValue: &mockRow{err: errors.New("count query error")},
	}
	qbErrCount := NewQueryBuilder[testModel, testMutator](
		dbErrCount,
		compiler,
		testTable,
		testModelHydrate,
		testMutatorDehydrate,
	)
	_, errCount := qbErrCount.PaginateWithCount(ctx, 10, 0)
	require.Error(t, errCount)
	assert.Contains(t, errCount.Error(), "count query error")

	// Case 3: Get Items Query error
	dbErrGet := &mockDb{
		queryRowValue: &mockRow{value: 100},
		queryErr:      errors.New("get query error"),
	}
	qbErrGet := NewQueryBuilder[testModel, testMutator](
		dbErrGet,
		compiler,
		testTable,
		testModelHydrate,
		testMutatorDehydrate,
	)
	_, errGet := qbErrGet.PaginateWithCount(ctx, 10, 0)
	require.Error(t, errGet)
	assert.Contains(t, errGet.Error(), "get query error")
}

// Test_QueryBuilder_Aggregates tests Min, Max, Avg, and Sum methods.
func Test_QueryBuilder_Aggregates(t *testing.T) {
	ctx := context.Background()
	compiler := grammar.NewPostgresGrammar()

	// 1. Min Success
	db := &mockDb{queryRowValue: &mockRow{value: int64(5)}}
	qb := NewQueryBuilder[testModel, testMutator](
		db,
		compiler,
		testTable,
		testModelHydrate,
		testMutatorDehydrate,
	)
	minVal, err := qb.Min(ctx, testSchema.ID)
	require.NoError(t, err)
	assert.Equal(t, int64(5), minVal)

	// Min Error
	dbErr := &mockDb{queryRowValue: &mockRow{err: errors.New("min err")}}
	qbErr := NewQueryBuilder[testModel, testMutator](
		dbErr,
		compiler,
		testTable,
		testModelHydrate,
		testMutatorDehydrate,
	)
	_, errMin := qbErr.Min(ctx, testSchema.ID)
	require.Error(t, errMin)
	assert.Contains(t, errMin.Error(), "min err")

	// 2. Max Success
	dbMax := &mockDb{queryRowValue: &mockRow{value: int64(20)}}
	qbMax := NewQueryBuilder[testModel, testMutator](
		dbMax,
		compiler,
		testTable,
		testModelHydrate,
		testMutatorDehydrate,
	)
	maxVal, err := qbMax.Max(ctx, testSchema.ID)
	require.NoError(t, err)
	assert.Equal(t, int64(20), maxVal)

	// Max Error
	_, errMax := qbErr.Max(ctx, testSchema.ID)
	require.Error(t, errMax)
	assert.Contains(t, errMax.Error(), "min err")

	// 3. Avg Success
	dbAvg := &mockDb{queryRowValue: &mockRow{value: int64(12)}}
	qbAvg := NewQueryBuilder[testModel, testMutator](
		dbAvg,
		compiler,
		testTable,
		testModelHydrate,
		testMutatorDehydrate,
	)
	avgVal, err := qbAvg.Avg(ctx, testSchema.ID)
	require.NoError(t, err)
	assert.Equal(t, int64(12), avgVal)

	// Avg Error
	_, errAvg := qbErr.Avg(ctx, testSchema.ID)
	require.Error(t, errAvg)
	assert.Contains(t, errAvg.Error(), "min err")

	// 4. Sum Success
	dbSum := &mockDb{queryRowValue: &mockRow{value: int64(50)}}
	qbSum := NewQueryBuilder[testModel, testMutator](
		dbSum,
		compiler,
		testTable,
		testModelHydrate,
		testMutatorDehydrate,
	)
	sumVal, err := qbSum.Sum(ctx, testSchema.ID)
	require.NoError(t, err)
	assert.Equal(t, int64(50), sumVal)

	// Sum Error
	_, errSum := qbErr.Sum(ctx, testSchema.ID)
	require.Error(t, errSum)
	assert.Contains(t, errSum.Error(), "min err")
}

// Test_QueryBuilder_Get_RowIterationError tests row iteration error in Get.
func Test_QueryBuilder_Get_RowIterationError(t *testing.T) {
	ctx := context.Background()
	compiler := grammar.NewPostgresGrammar()

	mRows := &mockRows{
		cols: []string{"id", "email"},
		records: [][]any{
			{int64(1), "alice@example.com"},
		},
		rowsErr: errors.New("iteration failed"),
	}
	db := &mockDb{queryRows: mRows}
	qb := NewQueryBuilder[testModel, testMutator](
		db,
		compiler,
		testTable,
		testModelHydrate,
		testMutatorDehydrate,
	)
	_, err := qb.Get(ctx)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "iteration failed")
}

// Test_QueryBuilder_InsertManyReturning_RowIterationError tests row error.
func Test_QueryBuilder_InsertManyReturning_RowIterationError(
	t *testing.T,
) {
	ctx := context.Background()
	compiler := grammar.NewPostgresGrammar()

	mRows := &mockRows{
		cols: []string{"id", "email"},
		records: [][]any{
			{int64(1), "alice@example.com"},
		},
		rowsErr: errors.New("insert iter failed"),
	}
	db := &mockDb{queryRows: mRows}
	qb := NewQueryBuilder[testModel, testMutator](
		db,
		compiler,
		testTable,
		testModelHydrate,
		testMutatorDehydrate,
	)
	muts := []testMutator{{}}
	_, err := qb.InsertManyReturning(ctx, muts)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "insert iter failed")
}

// Test_QueryBuilder_UpdateManyReturning_RowIterationError tests row error.
func Test_QueryBuilder_UpdateManyReturning_RowIterationError(
	t *testing.T,
) {
	ctx := context.Background()
	compiler := grammar.NewPostgresGrammar()

	mRows := &mockRows{
		cols: []string{"id", "email"},
		records: [][]any{
			{int64(1), "alice@example.com"},
		},
		rowsErr: errors.New("update iter failed"),
	}
	db := &mockDb{queryRows: mRows}
	qb := NewQueryBuilder[testModel, testMutator](
		db,
		compiler,
		testTable,
		testModelHydrate,
		testMutatorDehydrate,
	)
	emailVal := "test@test.com"
	mut := testMutator{Email: &emailVal}
	_, err := qb.UpdateManyReturning(ctx, mut)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "update iter failed")
}

// Test_QueryBuilder_UpdateReturning_RowIterationError tests row error
// in update.
func Test_QueryBuilder_UpdateReturning_RowIterationError(
	t *testing.T,
) {
	ctx := context.Background()
	compiler := grammar.NewPostgresGrammar()

	mRows := &mockRows{
		cols: []string{"id", "email"},
		records: [][]any{
			{int64(1), "alice@example.com"},
		},
		rowsErr: errors.New("update iter failed"),
	}
	db := &mockDb{queryRows: mRows}
	qb := NewQueryBuilder[testModel, testMutator](
		db,
		compiler,
		testTable,
		testModelHydrate,
		testMutatorDehydrate,
	)
	emailVal := "test@test.com"
	mut := testMutator{Email: &emailVal}
	_, err := qb.UpdateReturning(ctx, mut)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "update iter failed")
}

// Test_QueryBuilder_DeleteReturning_RowIterationError tests row error
// in delete.
func Test_QueryBuilder_DeleteReturning_RowIterationError(
	t *testing.T,
) {
	ctx := context.Background()
	compiler := grammar.NewPostgresGrammar()

	mRows := &mockRows{
		cols: []string{"id", "email"},
		records: [][]any{
			{int64(1), "alice@example.com"},
		},
		rowsErr: errors.New("delete iter failed"),
	}
	db := &mockDb{queryRows: mRows}
	qb := NewQueryBuilder[testModel, testMutator](
		db,
		compiler,
		testTable,
		testModelHydrate,
		testMutatorDehydrate,
	)
	_, err := qb.DeleteReturning(ctx)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "delete iter failed")
}

// Test_QueryBuilder_Paginate_Error tests error path of Paginate.
func Test_QueryBuilder_Paginate_Error(t *testing.T) {
	ctx := context.Background()
	compiler := grammar.NewPostgresGrammar()

	db := &mockDb{queryErr: errors.New("paginate get failed")}
	qb := NewQueryBuilder[testModel, testMutator](
		db,
		compiler,
		testTable,
		testModelHydrate,
		testMutatorDehydrate,
	)
	_, err := qb.Paginate(ctx, 10, 0)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "paginate get failed")
}

// Test_Where_WithBoolean tests WithBoolean method on all 11 concrete
// Where structs.
func Test_Where_WithBoolean(t *testing.T) {
	// 1. BasicWhere
	var w1 contract.Where = where.BasicWhere{Boolean: contract.BoolAnd}
	res1 := w1.WithBoolean(contract.BoolOr)
	assert.Equal(t, contract.BoolOr, res1.(where.BasicWhere).Boolean)

	// 2. BetweenWhere
	var w2 contract.Where = where.BetweenWhere{Boolean: contract.BoolAnd}
	res2 := w2.WithBoolean(contract.BoolOr)
	assert.Equal(t, contract.BoolOr, res2.(where.BetweenWhere).Boolean)

	// 3. ColumnWhere
	var w3 contract.Where = where.ColumnWhere{Boolean: contract.BoolAnd}
	res3 := w3.WithBoolean(contract.BoolOr)
	assert.Equal(t, contract.BoolOr, res3.(where.ColumnWhere).Boolean)

	// 4. DateWhere
	var w4 contract.Where = where.DateWhere{Boolean: contract.BoolAnd}
	res4 := w4.WithBoolean(contract.BoolOr)
	assert.Equal(t, contract.BoolOr, res4.(where.DateWhere).Boolean)

	// 5. ExistsWhere
	var w5 contract.Where = where.ExistsWhere{Boolean: contract.BoolAnd}
	res5 := w5.WithBoolean(contract.BoolOr)
	assert.Equal(t, contract.BoolOr, res5.(where.ExistsWhere).Boolean)

	// 6. InWhere
	var w6 contract.Where = where.InWhere{Boolean: contract.BoolAnd}
	res6 := w6.WithBoolean(contract.BoolOr)
	assert.Equal(t, contract.BoolOr, res6.(where.InWhere).Boolean)

	// 7. JsonWhere
	var w7 contract.Where = where.JsonWhere{Boolean: contract.BoolAnd}
	res7 := w7.WithBoolean(contract.BoolOr)
	assert.Equal(t, contract.BoolOr, res7.(where.JsonWhere).Boolean)

	// 8. NestedWhere
	var w8 contract.Where = where.NestedWhere{Boolean: contract.BoolAnd}
	res8 := w8.WithBoolean(contract.BoolOr)
	assert.Equal(t, contract.BoolOr, res8.(where.NestedWhere).Boolean)

	// 9. NullWhere
	var w9 contract.Where = where.NullWhere{Boolean: contract.BoolAnd}
	res9 := w9.WithBoolean(contract.BoolOr)
	assert.Equal(t, contract.BoolOr, res9.(where.NullWhere).Boolean)

	// 10. RawWhere
	var w10 contract.Where = where.RawWhere{Boolean: contract.BoolAnd}
	res10 := w10.WithBoolean(contract.BoolOr)
	assert.Equal(t, contract.BoolOr, res10.(where.RawWhere).Boolean)

	// 11. SubQueryWhere
	var w11 contract.Where = where.SubQueryWhere{Boolean: contract.BoolAnd}
	res11 := w11.WithBoolean(contract.BoolOr)
	assert.Equal(t, contract.BoolOr, res11.(where.SubQueryWhere).Boolean)
}

func Test_QueryBuilder_PaginateByKey(t *testing.T) {
	compiler := grammar.NewPostgresGrammar()

	tests := []struct {
		name      string
		keyCols   []contract.Column[testModel]
		dir       contract.SortDirection
		pageSize  uint64
		wheres    []contract.Where
		pages     []*mockRows
		stopAfter int
		wantIDs   []int64
		wantCalls int
		wantSQL2  string
		wantArgs2 []any
	}{
		{
			name:     "multi-page ascending single key",
			keyCols:  []contract.Column[testModel]{testSchema.ID},
			dir:      contract.SortAsc,
			pageSize: 2,
			pages: []*mockRows{
				{
					cols: []string{"id", "email"},
					records: [][]any{
						{int64(1), "a@example.com"},
						{int64(2), "b@example.com"},
					},
				},
				{
					cols: []string{"id", "email"},
					records: [][]any{
						{int64(3), "c@example.com"},
					},
				},
			},
			wantIDs:   []int64{1, 2, 3},
			wantCalls: 2,
			wantSQL2:  `WHERE "id" > $1 ORDER BY "id" ASC LIMIT 2`,
			wantArgs2: []any{new(int64(2))},
		},
		{
			name:     "multi-page descending single key",
			keyCols:  []contract.Column[testModel]{testSchema.ID},
			dir:      contract.SortDesc,
			pageSize: 2,
			pages: []*mockRows{
				{
					cols: []string{"id", "email"},
					records: [][]any{
						{int64(9), "z@example.com"},
						{int64(8), "y@example.com"},
					},
				},
				{
					cols:    []string{"id", "email"},
					records: [][]any{},
				},
			},
			wantIDs:   []int64{9, 8},
			wantCalls: 2,
			wantSQL2:  `WHERE "id" < $1 ORDER BY "id" DESC LIMIT 2`,
			wantArgs2: []any{new(int64(8))},
		},
		{
			name: "composite key lexicographic expansion",
			keyCols: []contract.Column[testModel]{
				testSchema.Email, testSchema.ID,
			},
			dir:      contract.SortAsc,
			pageSize: 1,
			pages: []*mockRows{
				{
					cols:    []string{"id", "email"},
					records: [][]any{{int64(10), "a@example.com"}},
				},
				{
					cols:    []string{"id", "email"},
					records: [][]any{},
				},
			},
			wantIDs:   []int64{10},
			wantCalls: 2,
			wantSQL2:  `WHERE ("email" > $1 OR ("email" = $2 AND "id" > $3)) ORDER BY "email" ASC, "id" ASC LIMIT 1`,
			wantArgs2: []any{new("a@example.com"), new("a@example.com"), new(int64(10))},
		},
		{
			name:     "nests top-level OR wheres before keyset predicate",
			keyCols:  []contract.Column[testModel]{testSchema.ID},
			dir:      contract.SortAsc,
			pageSize: 1,
			wheres: []contract.Where{
				testSchema.Email.Eq("a@example.com"),
				testSchema.Email.Eq("b@example.com").WithBoolean(contract.BoolOr),
			},
			pages: []*mockRows{
				{
					cols:    []string{"id", "email"},
					records: [][]any{{int64(5), "a@example.com"}},
				},
				{
					cols:    []string{"id", "email"},
					records: [][]any{},
				},
			},
			wantIDs:   []int64{5},
			wantCalls: 2,
			wantSQL2:  `WHERE ("email" = $1 OR "email" = $2) AND "id" > $3 ORDER BY "id" ASC LIMIT 1`,
			wantArgs2: []any{"a@example.com", "b@example.com", new(int64(5))},
		},
		{
			name:      "early break stops after first page",
			keyCols:   []contract.Column[testModel]{testSchema.ID},
			dir:       contract.SortAsc,
			pageSize:  2,
			stopAfter: 1,
			pages: []*mockRows{
				{
					cols: []string{"id", "email"},
					records: [][]any{
						{int64(1), "a@example.com"},
						{int64(2), "b@example.com"},
					},
				},
			},
			wantIDs:   []int64{1},
			wantCalls: 1,
		},
		{
			name:     "empty result set yields zero items",
			keyCols:  []contract.Column[testModel]{testSchema.ID},
			dir:      contract.SortAsc,
			pageSize: 2,
			pages: []*mockRows{
				{cols: []string{"id", "email"}, records: [][]any{}},
			},
			wantIDs:   nil,
			wantCalls: 1,
		},
	}

	errTests := []struct {
		name      string
		cancelCtx bool
		queryErr  error
		wantErr   error
	}{
		{
			name:      "canceled context yields context.Canceled",
			cancelCtx: true,
			wantErr:   context.Canceled,
		},
		{
			name:     "query error yields error",
			queryErr: errors.New("db failed"),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db := &mockDb{queryQueue: tt.pages}
			qb := NewQueryBuilder[testModel, testMutator](
				db, compiler, testTable, testModelHydrate, testMutatorDehydrate,
			)
			for _, w := range tt.wheres {
				qb.Where(w)
			}
			origWheres := len(qb.GetWheres())

			var gotIDs []int64
			for row, err := range qb.PaginateByKey(
				context.Background(), tt.keyCols, tt.dir, tt.pageSize,
			) {
				require.NoError(t, err)
				gotIDs = append(gotIDs, row.ID)
				if tt.stopAfter > 0 && len(gotIDs) == tt.stopAfter {
					break
				}
			}

			assert.Equal(t, tt.wantIDs, gotIDs)
			assert.Len(t, db.recordedSQL, tt.wantCalls)
			assert.Len(t, qb.GetWheres(), origWheres)
			assert.Empty(t, qb.GetOrders())
			if tt.wantSQL2 != "" {
				require.GreaterOrEqual(t, len(db.recordedSQL), 2)
				assert.Contains(t, db.recordedSQL[1], tt.wantSQL2)
				assert.Equal(t, tt.wantArgs2, db.recordedArgs[1])
			}
		})
	}

	for _, tt := range errTests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.Background()
			if tt.cancelCtx {
				var cancel context.CancelFunc
				ctx, cancel = context.WithCancel(ctx)
				cancel()
			}
			db := &mockDb{queryErr: tt.queryErr}
			qb := NewQueryBuilder[testModel, testMutator](
				db, compiler, testTable, testModelHydrate, testMutatorDehydrate,
			)

			var gotErr error
			for _, err := range qb.PaginateByKey(
				ctx, []contract.Column[testModel]{testSchema.ID},
				contract.SortAsc, 2,
			) {
				gotErr = err
			}
			require.Error(t, gotErr)
			if tt.wantErr != nil {
				require.ErrorIs(t, gotErr, tt.wantErr)
			}
		})
	}
}
