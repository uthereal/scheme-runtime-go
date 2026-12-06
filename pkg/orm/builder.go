package orm

import (
	"context"
	"errors"
	"fmt"
	"iter"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/uthereal/scheme-runtime-psql-go/pkg/contract"
	ormaip160 "github.com/uthereal/scheme-runtime-psql-go/pkg/orm/aip160"
	"github.com/uthereal/scheme-runtime-psql-go/pkg/orm/order"
	"github.com/uthereal/scheme-runtime-psql-go/pkg/orm/where"
	"go.chromium.org/luci/common/data/aip132"
	"go.chromium.org/luci/common/data/aip160"
	"go.einride.tech/aip/pagination"
)

// QueryBuilder compiles and executes SQL queries for a specific Model.
type QueryBuilder[Model any, Mutator any] struct {
	// db is the database connection interface.
	db contract.DB
	// compiler is the SQL compiler to compile the query state.
	compiler contract.SQLCompiler
	// schema is the metadata for the Model table.
	schema contract.TableMetadata[Model]
	// wheres is the list of filters to apply to the query.
	wheres []contract.Where
	// orders is the sorting criteria for the query.
	orders []contract.Order
	// relations is the list of relations to eager load.
	relations []contract.Relation[Model]
	// limit is the maximum number of rows to return.
	limit *uint64
	// offset is the number of rows to skip before returning.
	offset *uint64
	// distinct indicates whether to select unique records.
	distinct bool
	// groups is the columns to group results by.
	groups []string
	// havings is the filter conditions for grouped results.
	havings []contract.Where
	// aggregate is the select aggregate function state if any.
	aggregate *contract.AggregateState
	// columns is the list of specific columns to select.
	columns []string
	// hydrate is the function to populate model from columns.
	hydrate func(model *Model, columns []string) []any
	// dehydrate is the function to extract columns/values from mutator.
	dehydrate func(mutator *Mutator) ([]string, []any)
	// onConflict is the conflict resolution configuration for insert queries.
	onConflict *contract.OnConflictClause
}

// NewQueryBuilder creates a new QueryBuilder instance.
func NewQueryBuilder[Model any, Mutator any](
	db contract.DB,
	compiler contract.SQLCompiler,
	schema contract.TableMetadata[Model],
	hydrate func(model *Model, columns []string) []any,
	dehydrate func(mutator *Mutator) ([]string, []any),
) *QueryBuilder[Model, Mutator] {
	return &QueryBuilder[Model, Mutator]{
		db:        db,
		compiler:  compiler,
		schema:    schema,
		hydrate:   hydrate,
		dehydrate: dehydrate,
	}
}

// Clone creates a shallow copy of the QueryBuilder state.
func (qb *QueryBuilder[Model, Mutator]) Clone() *QueryBuilder[
	Model,
	Mutator,
] {
	var conflictClone *contract.OnConflictClause
	if qb.onConflict != nil {
		var conflictsCopy []string
		if qb.onConflict.ConflictColumns != nil {
			conflictsCopy = make(
				[]string,
				len(qb.onConflict.ConflictColumns),
			)
			copy(conflictsCopy, qb.onConflict.ConflictColumns)
		}

		var updatesCopy []string
		if qb.onConflict.UpdateColumns != nil {
			updatesCopy = make(
				[]string,
				len(qb.onConflict.UpdateColumns),
			)
			copy(updatesCopy, qb.onConflict.UpdateColumns)
		}

		conflictClone = &contract.OnConflictClause{
			Action:          qb.onConflict.Action,
			ConflictColumns: conflictsCopy,
			UpdateColumns:   updatesCopy,
		}
	}

	return &QueryBuilder[Model, Mutator]{
		db:         qb.db,
		compiler:   qb.compiler,
		schema:     qb.schema,
		wheres:     append([]contract.Where(nil), qb.wheres...),
		orders:     append([]contract.Order(nil), qb.orders...),
		relations:  append([]contract.Relation[Model](nil), qb.relations...),
		limit:      qb.limit,
		offset:     qb.offset,
		distinct:   qb.distinct,
		groups:     append([]string(nil), qb.groups...),
		havings:    append([]contract.Where(nil), qb.havings...),
		aggregate:  qb.aggregate,
		columns:    append([]string(nil), qb.columns...),
		hydrate:    qb.hydrate,
		dehydrate:  qb.dehydrate,
		onConflict: conflictClone,
	}
}

// SetDB updates the database connection of the QueryBuilder.
func (qb *QueryBuilder[Model, Mutator]) SetDB(db contract.DB) {
	qb.db = db
}

// GetSchemaName returns the schema name of the model.
func (qb *QueryBuilder[Model, Mutator]) GetSchemaName() string {
	return qb.schema.SchemaName
}

// GetTableName returns the table name of the model.
func (qb *QueryBuilder[Model, Mutator]) GetTableName() string {
	return qb.schema.TableName
}

// GetDefaultColumns returns the default columns to select from the table.
func (qb *QueryBuilder[Model, Mutator]) GetDefaultColumns() []string {
	cols := make([]string, len(qb.schema.DefaultColumns))
	for i, col := range qb.schema.DefaultColumns {
		cols[i] = col.ColumnName()
	}
	return cols
}

// GetColumnCastAndTypedSlice retrieves the SQL cast suffix, converts
// the untyped slice of values to its strongly-typed counterpart, and returns
// whether it is an array.
func (qb *QueryBuilder[Model, Mutator]) GetColumnCastAndTypedSlice(
	colName string,
	slice []any,
) (string, any, bool) {
	for _, col := range qb.schema.DefaultColumns {
		if col.ColumnName() != colName {
			continue
		}
		return col.PostgresCast(), col.ToTypedSlice(slice), col.IsArray()
	}
	return "::text[]", slice, false
}

// GetSelectedColumns returns the selected columns for the query.
func (qb *QueryBuilder[Model, Mutator]) GetSelectedColumns() []string {
	if len(qb.columns) > 0 {
		return qb.columns
	}
	return qb.GetDefaultColumns()
}

// Select sets the specific columns to select from the table.
func (qb *QueryBuilder[Model, Mutator]) Select(
	columns ...contract.Column[Model],
) *QueryBuilder[Model, Mutator] {
	qb.columns = make([]string, len(columns))
	for i, col := range columns {
		qb.columns[i] = col.ColumnName()
	}
	return qb
}

// IsDistinct returns whether the query selects unique records.
func (qb *QueryBuilder[Model, Mutator]) IsDistinct() bool {
	return qb.distinct
}

// GetAggregate returns the aggregate state of the query or nil if not set.
func (qb *QueryBuilder[Model, Mutator]) GetAggregate() *contract.AggregateState {
	return qb.aggregate
}

// GetWheres returns the slice of where clauses applied to the query.
func (qb *QueryBuilder[Model, Mutator]) GetWheres() []contract.Where {
	return qb.wheres
}

// GetOrders returns the slice of order clauses applied to the query.
func (qb *QueryBuilder[Model, Mutator]) GetOrders() []contract.Order {
	return qb.orders
}

// GetGroups returns the slice of group by columns.
func (qb *QueryBuilder[Model, Mutator]) GetGroups() []string {
	return qb.groups
}

// GetHavings returns the slice of having clauses applied to the query.
func (qb *QueryBuilder[Model, Mutator]) GetHavings() []contract.Where {
	return qb.havings
}

// GetLimit returns the limit and true if it is set.
func (qb *QueryBuilder[Model, Mutator]) GetLimit() (
	uint64,
	bool,
) {
	if qb.limit == nil {
		return 0, false
	}
	return *qb.limit, true
}

// GetOffset returns the offset and true if it is set.
func (qb *QueryBuilder[Model, Mutator]) GetOffset() (
	uint64,
	bool,
) {
	if qb.offset == nil {
		return 0, false
	}
	return *qb.offset, true
}

// GetOnConflict returns the conflict resolution clause if configured.
func (qb *QueryBuilder[Model, Mutator]) GetOnConflict() *contract.OnConflictClause {
	return qb.onConflict
}

// OnConflictUpdate configures the query to perform DO UPDATE SET on conflict.
// Populated column names from updateMutator are used to construct assignments
// where values are set from EXCLUDED.<column>, excluding conflict targets.
func (qb *QueryBuilder[Model, Mutator]) OnConflictUpdate(
	conflictColumn contract.Column[Model],
	updateMutator Mutator,
	extraConflictColumns ...contract.Column[Model],
) *QueryBuilder[Model, Mutator] {
	conflicts := make([]string, 1+len(extraConflictColumns))
	conflicts[0] = conflictColumn.ColumnName()
	for i, col := range extraConflictColumns {
		conflicts[i+1] = col.ColumnName()
	}
	mapColumnToIsConflict := make(map[string]bool, len(conflicts))
	for _, col := range conflicts {
		mapColumnToIsConflict[col] = true
	}
	rawUpdateCols, _ := qb.dehydrate(&updateMutator)
	updateCols := make([]string, 0, len(rawUpdateCols))
	for _, col := range rawUpdateCols {
		if mapColumnToIsConflict[col] {
			continue
		}
		updateCols = append(updateCols, col)
	}
	qb.onConflict = &contract.OnConflictClause{
		Action:          contract.OnConflictDoUpdate,
		ConflictColumns: conflicts,
		UpdateColumns:   updateCols,
	}
	return qb
}

// OnConflictDoNothing configures the query to perform DO NOTHING on conflict.
func (qb *QueryBuilder[Model, Mutator]) OnConflictDoNothing(
	conflictColumns ...contract.Column[Model],
) *QueryBuilder[Model, Mutator] {
	conflicts := make([]string, len(conflictColumns))
	for i, col := range conflictColumns {
		conflicts[i] = col.ColumnName()
	}
	qb.onConflict = &contract.OnConflictClause{
		Action:          contract.OnConflictDoNothing,
		ConflictColumns: conflicts,
	}
	return qb
}

// Limit sets the maximum number of records to return.
func (qb *QueryBuilder[Model, Mutator]) Limit(
	limit uint64,
) *QueryBuilder[Model, Mutator] {
	qb.limit = &limit
	return qb
}

// Offset sets the number of records to skip before starting to return rows.
func (qb *QueryBuilder[Model, Mutator]) Offset(
	offset uint64,
) *QueryBuilder[Model, Mutator] {
	qb.offset = &offset
	return qb
}

// Where appends any valid Where clause.
func (qb *QueryBuilder[Model, Mutator]) Where(
	w contract.Where,
) *QueryBuilder[Model, Mutator] {
	qb.wheres = append(qb.wheres, w)
	return qb
}

// nestWheres groups where conditions into a nested where clause joined by
// the specified boolean.
func (qb *QueryBuilder[Model, Mutator]) nestWheres(
	parts []contract.Where,
	boolean contract.BooleanOperator,
	not bool,
) contract.Where {
	for i := 1; i < len(parts); i++ {
		parts[i] = parts[i].WithBoolean(boolean)
	}
	subQB := NewQueryBuilder[Model, Mutator](
		nil,
		nil,
		contract.TableMetadata[Model]{},
		nil,
		nil,
	)
	subQB.wheres = parts
	return where.NestedWhere{
		Query:   subQB,
		Not:     not,
		Boolean: contract.BoolAnd,
	}
}

// buildGlobalCondition builds an OR-joined condition across all global fields.
func (qb *QueryBuilder[Model, Mutator]) buildGlobalCondition(
	cmp *aip160.Comparable,
	globalFields []contract.Aip160Field[contract.Where],
) (contract.Where, error) {
	if len(globalFields) == 0 {
		return nil, errors.New("global filter expressions are not supported")
	}

	arg := &aip160.Arg{Comparable: cmp}
	conds := make([]contract.Where, len(globalFields))
	for i, field := range globalFields {
		cond, err := field.BuildCondition(contract.OpHas, arg)
		if err != nil {
			return nil, fmt.Errorf(
				"failed to build global condition for %q -> %w",
				cmp.Member.Input(),
				err,
			)
		}
		conds[i] = cond
	}

	if len(conds) == 1 {
		return conds[0], nil
	}
	return qb.nestWheres(conds, contract.BoolOr, false), nil
}

// WhereAip160 parses and appends an AIP-160 filter string to the query.
func (qb *QueryBuilder[Model, Mutator]) WhereAip160(
	filter string,
	globalFields []contract.Aip160Field[contract.Where],
	mapColumnNameToAip160Field map[string]contract.Aip160Field[contract.Where],
) (*QueryBuilder[Model, Mutator], error) {
	if strings.TrimSpace(filter) == "" {
		return qb, nil
	}

	f, err := aip160.ParseFilter(filter)
	if err != nil {
		return nil, fmt.Errorf(
			"failed to parse filter %q -> %w",
			filter,
			err,
		)
	}

	var stack []contract.Where

	err = ormaip160.IterativeWalk(f, func(node any) error {
		switch n := node.(type) {
		case *aip160.Restriction:
			if n.Comparator == "" {
				cond, globalErr := qb.buildGlobalCondition(
					n.Comparable,
					globalFields,
				)
				if globalErr != nil {
					return globalErr
				}
				stack = append(stack, cond)
				return nil
			}

			fieldName := n.Comparable.Member.Input()
			field, ok := mapColumnNameToAip160Field[fieldName]
			if !ok {
				return fmt.Errorf(
					"filter field %q not supported",
					fieldName,
				)
			}

			op := contract.Aip160Operator(n.Comparator)
			if !ormaip160.HasOperator(field.Type(), op) {
				return fmt.Errorf(
					"filter field %q with type %q does not support operator %q",
					fieldName,
					field.Type(),
					op,
				)
			}

			cond, err := field.BuildCondition(op, n.Arg)
			if err != nil {
				return fmt.Errorf(
					"failed to build condition for field %q -> %w",
					fieldName,
					err,
				)
			}
			stack = append(stack, cond)

		case *aip160.Term:
			if n.Negated {
				var item contract.Where
				var popErr error
				item, stack, popErr = ormaip160.Pop(stack)
				if popErr != nil {
					return popErr
				}
				stack = append(
					stack,
					qb.nestWheres(
						[]contract.Where{item},
						contract.BoolAnd,
						true,
					),
				)
			}

		case *aip160.Factor:
			var combineErr error
			stack, combineErr = ormaip160.Combine(
				stack,
				len(n.Terms),
				func(
					parts ...contract.Where,
				) (contract.Where, error) {
					return qb.nestWheres(
						parts,
						contract.BoolOr,
						false,
					), nil
				},
			)
			if combineErr != nil {
				return combineErr
			}

		case *aip160.Sequence:
			var combineErr error
			stack, combineErr = ormaip160.Combine(
				stack,
				len(n.Factors),
				func(
					parts ...contract.Where,
				) (contract.Where, error) {
					return qb.nestWheres(
						parts,
						contract.BoolAnd,
						false,
					), nil
				},
			)
			if combineErr != nil {
				return combineErr
			}

		case *aip160.Expression:
			var combineErr error
			stack, combineErr = ormaip160.Combine(
				stack,
				len(n.Sequences),
				func(
					parts ...contract.Where,
				) (contract.Where, error) {
					return qb.nestWheres(
						parts,
						contract.BoolAnd,
						false,
					), nil
				},
			)
			if combineErr != nil {
				return combineErr
			}
		}
		return nil
	})

	if err != nil {
		return nil, err
	}

	qb.wheres = append(qb.wheres, stack...)
	return qb, nil
}

// OrderBy appends any valid Order clause.
func (qb *QueryBuilder[Model, Mutator]) OrderBy(
	o contract.Order,
) *QueryBuilder[Model, Mutator] {
	qb.orders = append(qb.orders, o)
	return qb
}

// OrderByAip132 parses and appends an AIP-132 order string to the query.
func (qb *QueryBuilder[Model, Mutator]) OrderByAip132(
	orderBy string,
	mapColumnNameToOrderFunc map[string]func(
		direction contract.SortDirection,
	) contract.Order,
) (*QueryBuilder[Model, Mutator], error) {
	orderBy = strings.TrimSpace(orderBy)
	if orderBy == "" {
		return qb, nil
	}

	parsedOrders, err := aip132.ParseOrderBy(orderBy)
	if err != nil {
		return nil, fmt.Errorf("invalid order_by syntax -> %w", err)
	}

	for _, orderClause := range parsedOrders {
		fieldPath := orderClause.FieldPath.String()

		orderBuilderFunc, ok := mapColumnNameToOrderFunc[fieldPath]
		if !ok {
			return nil, fmt.Errorf(
				"sorting by field %q is not supported",
				fieldPath,
			)
		}

		direction := contract.SortAsc
		if orderClause.Descending {
			direction = contract.SortDesc
		}

		qb.orders = append(qb.orders, orderBuilderFunc(direction))
	}

	return qb, nil
}

// With appends relation contracts bound to this exact Model type.
func (qb *QueryBuilder[Model, Mutator]) With(
	relations ...contract.Relation[Model],
) *QueryBuilder[Model, Mutator] {
	qb.relations = append(qb.relations, relations...)
	return qb
}

// Distinct marks the query to select unique records.
func (qb *QueryBuilder[Model, Mutator]) Distinct() *QueryBuilder[
	Model,
	Mutator,
] {
	qb.distinct = true
	return qb
}

// GroupBy adds columns to group the query results by.
func (qb *QueryBuilder[Model, Mutator]) GroupBy(
	columns ...string,
) *QueryBuilder[Model, Mutator] {
	qb.groups = append(qb.groups, columns...)
	return qb
}

// Having appends a condition for filtering grouped results.
func (qb *QueryBuilder[Model, Mutator]) Having(
	w contract.Where,
) *QueryBuilder[Model, Mutator] {
	qb.havings = append(qb.havings, w)
	return qb
}

// Get executes the query and returns all matching records.
func (qb *QueryBuilder[Model, Mutator]) Get(
	ctx context.Context,
) ([]Model, error) {
	sql, bindings := qb.compiler.CompileSelect(qb)
	rows, err := qb.db.Query(ctx, sql, bindings...)
	if err != nil {
		return nil, fmt.Errorf(
			"failed executing query -> %w",
			err,
		)
	}
	defer rows.Close()

	cols := qb.GetSelectedColumns()
	var results []Model
	for rows.Next() {
		var m Model
		pointers := qb.hydrate(&m, cols)
		err = rows.Scan(pointers...)
		if err != nil {
			return nil, fmt.Errorf(
				"failed scanning database row -> %w",
				err,
			)
		}
		results = append(results, m)
	}

	err = rows.Err()
	if err != nil {
		return nil, fmt.Errorf(
			"row iteration error -> %w",
			err,
		)
	}

	if len(qb.relations) > 0 {
		for _, rel := range qb.relations {
			err = rel.EagerLoad(ctx, qb.db, results)
			if err != nil {
				return nil, fmt.Errorf(
					"failed to eager load relation -> %w",
					err,
				)
			}
		}
	}

	return results, nil
}

// First executes the query and returns the first matching record.
func (qb *QueryBuilder[Model, Mutator]) First(
	ctx context.Context,
) (*Model, error) {
	cloned := qb.Clone()
	cloned.Limit(1)
	results, err := cloned.Get(ctx)
	if err != nil {
		return nil, err
	}
	if len(results) == 0 {
		return nil, pgx.ErrNoRows
	}
	return &results[0], nil
}

// Count executes the query and returns the count of matching records.
func (qb *QueryBuilder[Model, Mutator]) Count(
	ctx context.Context,
) (uint64, error) {
	cloned := qb.Clone()
	cloned.orders = nil
	cloned.aggregate = &contract.AggregateState{
		Function: contract.AggCount,
		Column:   "*",
	}
	sql, bindings := qb.compiler.CompileSelect(cloned)
	var count uint64
	row := qb.db.QueryRow(ctx, sql, bindings...)
	err := row.Scan(&count)
	if err != nil {
		return 0, fmt.Errorf(
			"failed executing count scan -> %w",
			err,
		)
	}
	return count, nil
}

// Exists checks whether any records match the query conditions.
func (qb *QueryBuilder[Model, Mutator]) Exists(
	ctx context.Context,
) (bool, error) {
	count, err := qb.Count(ctx)
	if err != nil {
		return false, err
	}
	return count > 0, nil
}

// Insert inserts a single mutator record into the database.
// It returns true if the row was inserted, or false if it was skipped
// (e.g. ON CONFLICT DO NOTHING).
func (qb *QueryBuilder[Model, Mutator]) Insert(
	ctx context.Context,
	mutator Mutator,
) (bool, error) {
	affected, err := qb.InsertMany(ctx, []Mutator{mutator})
	if err != nil {
		return false, err
	}
	return affected > 0, nil
}

// InsertMany inserts multiple mutator records into the database.
// It returns the number of rows affected (inserted).
func (qb *QueryBuilder[Model, Mutator]) InsertMany(
	ctx context.Context,
	mutators []Mutator,
) (int64, error) {
	if len(mutators) == 0 {
		return 0, nil
	}
	values := make([][]contract.ColumnValue, len(mutators))
	for i := range mutators {
		values[i] = qb.mutatorToColumnValues(&mutators[i])
	}
	sql, bindings := qb.compiler.CompileInsert(qb, values)
	tag, err := qb.db.Exec(ctx, sql, bindings...)
	if err != nil {
		return 0, fmt.Errorf(
			"failed executing bulk insert -> %w",
			err,
		)
	}
	return tag.RowsAffected(), nil
}

// beginTx initiates a database transaction using the underlying DB.
func (qb *QueryBuilder[Model, Mutator]) beginTx(
	ctx context.Context,
) (pgx.Tx, error) {
	return qb.db.Begin(ctx)
}

// Update updates a single record matching query conditions within a
// transaction. If more than 1 row is affected, the transaction rolls back
// and an error is returned. If 0 rows match, pgx.ErrNoRows is returned.
func (qb *QueryBuilder[Model, Mutator]) Update(
	ctx context.Context,
	mutator Mutator,
) error {
	values := qb.mutatorToColumnValues(&mutator)
	if len(values) == 0 {
		return errors.New("update mutator has no fields set")
	}
	tx, err := qb.beginTx(ctx)
	if err != nil {
		return fmt.Errorf(
			"failed to begin update transaction -> %w",
			err,
		)
	}
	defer func() {
		_ = tx.Rollback(context.WithoutCancel(ctx))
	}()

	txQb := qb.Clone()
	txQb.SetDB(tx)
	sql, bindings := txQb.compiler.CompileUpdate(txQb, values)
	tag, err := tx.Exec(ctx, sql, bindings...)
	if err != nil {
		return fmt.Errorf(
			"failed executing update -> %w",
			err,
		)
	}
	rowsAffected := tag.RowsAffected()
	if rowsAffected == 0 {
		return pgx.ErrNoRows
	}
	if rowsAffected > 1 {
		return fmt.Errorf(
			"update affected %d rows -> expected at most 1 -> %w",
			rowsAffected,
			contract.ErrMultipleRowsAffected,
		)
	}
	err = tx.Commit(ctx)
	if err != nil {
		return fmt.Errorf(
			"failed committing update transaction -> %w",
			err,
		)
	}
	return nil
}

// UpdateMany updates records matching the query conditions without returning.
func (qb *QueryBuilder[Model, Mutator]) UpdateMany(
	ctx context.Context,
	mutator Mutator,
) error {
	values := qb.mutatorToColumnValues(&mutator)
	if len(values) == 0 {
		return errors.New("update mutator has no fields set")
	}
	sql, bindings := qb.compiler.CompileUpdate(qb, values)
	_, err := qb.db.Exec(ctx, sql, bindings...)
	if err != nil {
		return fmt.Errorf(
			"failed executing bulk update -> %w",
			err,
		)
	}
	return nil
}

// Delete deletes records matching the query conditions.
func (qb *QueryBuilder[Model, Mutator]) Delete(
	ctx context.Context,
) error {
	sql, bindings := qb.compiler.CompileDelete(qb)
	_, err := qb.db.Exec(ctx, sql, bindings...)
	if err != nil {
		return fmt.Errorf(
			"failed executing delete -> %w",
			err,
		)
	}
	return nil
}

// InsertReturning inserts a single record and returns the hydrated model.
func (qb *QueryBuilder[Model, Mutator]) InsertReturning(
	ctx context.Context,
	mutator Mutator,
) (*Model, error) {
	results, err := qb.InsertManyReturning(ctx, []Mutator{mutator})
	if err != nil {
		return nil, err
	}
	if len(results) == 0 {
		return nil, pgx.ErrNoRows
	}
	return results[0], nil
}

// InsertManyReturning inserts multiple records and returns hydrated models.
func (qb *QueryBuilder[Model, Mutator]) InsertManyReturning(
	ctxQuery context.Context,
	mutators []Mutator,
) ([]*Model, error) {
	values := make([][]contract.ColumnValue, len(mutators))
	for i := range mutators {
		values[i] = qb.mutatorToColumnValues(&mutators[i])
	}
	cols := qb.GetDefaultColumns()
	sql, bindings := qb.compiler.CompileInsertReturning(
		qb,
		values,
		cols,
	)
	rows, err := qb.db.Query(ctxQuery, sql, bindings...)
	if err != nil {
		return nil, fmt.Errorf(
			"failed executing insert returning -> %w",
			err,
		)
	}
	defer rows.Close()

	results := make([]*Model, 0, len(mutators))
	for rows.Next() {
		var m Model
		pointers := qb.hydrate(&m, cols)
		err = rows.Scan(pointers...)
		if err != nil {
			return nil, err
		}
		results = append(results, &m)
	}
	err = rows.Err()
	if err != nil {
		return nil, fmt.Errorf("row iteration error -> %w", err)
	}
	return results, nil
}

// UpdateReturning updates a single record and returns the hydrated model
// within a transaction. If more than 1 row is modified, the transaction
// rolls back and an error is returned. If 0 rows match, pgx.ErrNoRows is
// returned.
func (qb *QueryBuilder[Model, Mutator]) UpdateReturning(
	ctx context.Context,
	mutator Mutator,
) (*Model, error) {
	values := qb.mutatorToColumnValues(&mutator)
	if len(values) == 0 {
		return nil, errors.New("update mutator has no fields set")
	}
	tx, err := qb.beginTx(ctx)
	if err != nil {
		return nil, fmt.Errorf(
			"failed to begin update transaction -> %w",
			err,
		)
	}
	defer func() {
		_ = tx.Rollback(context.WithoutCancel(ctx))
	}()

	txQb := qb.Clone()
	txQb.SetDB(tx)
	results, err := txQb.UpdateManyReturning(ctx, mutator)
	if err != nil {
		return nil, err
	}
	if len(results) == 0 {
		return nil, pgx.ErrNoRows
	}
	if len(results) > 1 {
		return nil, fmt.Errorf(
			"update affected %d rows -> expected at most 1 -> %w",
			len(results),
			contract.ErrMultipleRowsAffected,
		)
	}
	err = tx.Commit(ctx)
	if err != nil {
		return nil, fmt.Errorf(
			"failed committing update transaction -> %w",
			err,
		)
	}
	return results[0], nil
}

// UpdateManyReturning updates records and returns the hydrated models.
func (qb *QueryBuilder[Model, Mutator]) UpdateManyReturning(
	ctxQuery context.Context,
	mutator Mutator,
) ([]*Model, error) {
	values := qb.mutatorToColumnValues(&mutator)
	if len(values) == 0 {
		return nil, errors.New("update mutator has no fields set")
	}
	cols := qb.GetDefaultColumns()
	sql, bindings := qb.compiler.CompileUpdateReturning(
		qb,
		values,
		cols,
	)
	rows, err := qb.db.Query(ctxQuery, sql, bindings...)
	if err != nil {
		return nil, fmt.Errorf(
			"failed executing update returning -> %w",
			err,
		)
	}
	defer rows.Close()

	var results []*Model
	for rows.Next() {
		var m Model
		pointers := qb.hydrate(&m, cols)
		err = rows.Scan(pointers...)
		if err != nil {
			return nil, err
		}
		results = append(results, &m)
	}
	err = rows.Err()
	if err != nil {
		return nil, fmt.Errorf("row iteration error -> %w", err)
	}
	return results, nil
}

// DeleteReturning deletes records and returns the hydrated models.
func (qb *QueryBuilder[Model, Mutator]) DeleteReturning(
	ctxQuery context.Context,
) ([]*Model, error) {
	cols := qb.GetDefaultColumns()
	sql, bindings := qb.compiler.CompileDeleteReturning(
		qb,
		cols,
	)
	rows, err := qb.db.Query(ctxQuery, sql, bindings...)
	if err != nil {
		return nil, fmt.Errorf(
			"failed executing delete returning -> %w",
			err,
		)
	}
	defer rows.Close()

	var results []*Model
	for rows.Next() {
		var m Model
		pointers := qb.hydrate(&m, cols)
		err = rows.Scan(pointers...)
		if err != nil {
			return nil, err
		}
		results = append(results, &m)
	}
	err = rows.Err()
	if err != nil {
		return nil, fmt.Errorf("row iteration error -> %w", err)
	}
	return results, nil
}

// Paginate retrieves a slice of models within the limit and offset.
func (qb *QueryBuilder[Model, Mutator]) Paginate(
	ctx context.Context,
	limit uint64,
	offset uint64,
) (contract.PaginateResult[Model], error) {
	cloned := qb.Clone()
	cloned.Limit(limit + 1).Offset(offset)
	items, err := cloned.Get(ctx)
	if err != nil {
		return contract.PaginateResult[Model]{}, err
	}

	hasMore := false
	if len(items) > int(limit) {
		hasMore = true
		items = items[:limit]
	}
	return contract.PaginateResult[Model]{
		Items:   items,
		HasMore: hasMore,
	}, nil
}

// PaginateAip158 implements AIP-158 pagination for the query.
func (qb *QueryBuilder[Model, Mutator]) PaginateAip158(
	ctx context.Context,
	req pagination.Request,
	defaultPageSize int32,
) (contract.PaginateAip158Result[Model], error) {
	pageToken, err := pagination.ParsePageToken(req)
	if err != nil {
		return contract.PaginateAip158Result[Model]{}, fmt.Errorf(
			"failed to parse page token -> %w",
			err,
		)
	}

	pageSize := req.GetPageSize()
	if pageSize <= 0 {
		pageSize = defaultPageSize
	}

	cloned := qb.Clone()
	cloned.Limit(uint64(pageSize) + 1).Offset(uint64(pageToken.Offset))
	items, err := cloned.Get(ctx)
	if err != nil {
		return contract.PaginateAip158Result[Model]{}, err
	}

	var nextPageToken string
	if len(items) > int(pageSize) {
		items = items[:pageSize]
		nextPageToken = pageToken.Next(req).String()
	}

	return contract.PaginateAip158Result[Model]{
		Items:         items,
		NextPageToken: nextPageToken,
	}, nil
}

// PaginateWithCount retrieves a slice of models and total count.
func (qb *QueryBuilder[Model, Mutator]) PaginateWithCount(
	ctx context.Context,
	limit uint64,
	offset uint64,
) (contract.PaginateCountResult[Model], error) {
	total, err := qb.Count(ctx)
	if err != nil {
		return contract.PaginateCountResult[Model]{}, err
	}

	cloned := qb.Clone()
	cloned.Limit(limit).Offset(offset)
	items, err := cloned.Get(ctx)
	if err != nil {
		return contract.PaginateCountResult[Model]{}, err
	}

	return contract.PaginateCountResult[Model]{
		Items:      items,
		TotalCount: int64(total),
	}, nil
}

// PaginateByKey streams matching models one-by-one in dir order over keyCols
// using stateless keyset pagination (LIMIT pageSize per round-trip).
//
// Each page executes an independent SQL query without holding a transaction
// open between pages, making it safe against concurrent row deletions or
// filter-set mutations. keyCols must form a unique, non-null, ordered key
// (e.g. a primary key UUIDv7, bigint ID, or composite key like [created_at, id]).
func (qb *QueryBuilder[Model, Mutator]) PaginateByKey(
	ctx context.Context,
	keyCols []contract.Column[Model],
	dir contract.SortDirection,
	pageSize uint64,
) iter.Seq2[Model, error] {
	return func(yield func(Model, error) bool) {
		var zero Model

		colNames := make([]string, len(keyCols))
		orders := make([]contract.Order, len(keyCols))
		for i, col := range keyCols {
			colNames[i] = col.ColumnName()
			orders[i] = order.ColumnOrder{
				Column:    colNames[i],
				Direction: dir,
			}
		}

		op := contract.OpGreaterThan
		if dir == contract.SortDesc {
			op = contract.OpLessThan
		}

		// Clone base query, reset caller limit/offset/orders, and nest
		// existing wheres so AND (keyset) cannot be broken by top-level OR.
		base := qb.Clone()
		base.limit = nil
		base.offset = nil
		base.orders = orders
		if len(base.wheres) > 1 {
			nested := NewQueryBuilder[Model, Mutator](
				nil, nil, contract.TableMetadata[Model]{}, nil, nil,
			)
			nested.wheres = base.wheres
			base.wheres = []contract.Where{
				where.NestedWhere{
					Query:   nested,
					Boolean: contract.BoolAnd,
				},
			}
		}

		var lastKeys []any

		for ctx.Err() == nil {
			pageQB := base.Clone().Limit(pageSize)
			if len(lastKeys) > 0 {
				if len(colNames) == 1 {
					pageQB.Where(where.BasicWhere{
						Column:   colNames[0],
						Operator: op,
						Value:    lastKeys[0],
						Boolean:  contract.BoolAnd,
					})
				} else {
					branches := make([]contract.Where, len(colNames))
					for i := range colNames {
						parts := make([]contract.Where, i+1)
						for j := range i {
							parts[j] = where.BasicWhere{
								Column:   colNames[j],
								Operator: contract.OpEqual,
								Value:    lastKeys[j],
								Boolean:  contract.BoolAnd,
							}
						}
						parts[i] = where.BasicWhere{
							Column:   colNames[i],
							Operator: op,
							Value:    lastKeys[i],
							Boolean:  contract.BoolAnd,
						}
						if len(parts) == 1 {
							branches[i] = parts[0]
						} else {
							branches[i] = qb.nestWheres(
								parts, contract.BoolAnd, false,
							)
						}
					}
					pageQB.Where(
						qb.nestWheres(branches, contract.BoolOr, false),
					)
				}
			}

			rows, err := pageQB.Get(ctx)
			if err != nil {
				yield(zero, err)
				return
			}
			if len(rows) == 0 {
				return
			}

			for i := range rows {
				if !yield(rows[i], nil) {
					return
				}
			}
			if uint64(len(rows)) < pageSize {
				return
			}

			lastRow := rows[len(rows)-1]
			lastKeys = qb.hydrate(&lastRow, colNames)
		}

		if ctx.Err() != nil {
			yield(zero, ctx.Err())
		}
	}
}

// Min calculates the minimum value of a column.
func (qb *QueryBuilder[Model, Mutator]) Min[T any](
	ctx context.Context,
	column interface {
		contract.Column[Model]
		BindType() T
	},
) (T, error) {
	cloned := qb.Clone()
	cloned.aggregate = &contract.AggregateState{
		Function: contract.AggMin,
		Column:   column.ColumnName(),
	}
	sql, bindings := qb.compiler.CompileSelect(cloned)
	var res T
	row := qb.db.QueryRow(ctx, sql, bindings...)
	err := row.Scan(&res)
	if err != nil {
		return res, fmt.Errorf(
			"failed executing min aggregate scan -> %w",
			err,
		)
	}
	return res, nil
}

// Max calculates the maximum value of a column.
func (qb *QueryBuilder[Model, Mutator]) Max[T any](
	ctx context.Context,
	column interface {
		contract.Column[Model]
		BindType() T
	},
) (T, error) {
	cloned := qb.Clone()
	cloned.aggregate = &contract.AggregateState{
		Function: contract.AggMax,
		Column:   column.ColumnName(),
	}
	sql, bindings := qb.compiler.CompileSelect(cloned)
	var res T
	row := qb.db.QueryRow(ctx, sql, bindings...)
	err := row.Scan(&res)
	if err != nil {
		return res, fmt.Errorf(
			"failed executing max aggregate scan -> %w",
			err,
		)
	}
	return res, nil
}

// Avg calculates the average value of a column.
func (qb *QueryBuilder[Model, Mutator]) Avg[T any](
	ctx context.Context,
	column interface {
		contract.Column[Model]
		BindType() T
	},
) (T, error) {
	cloned := qb.Clone()
	cloned.aggregate = &contract.AggregateState{
		Function: contract.AggAvg,
		Column:   column.ColumnName(),
	}
	sql, bindings := qb.compiler.CompileSelect(cloned)
	var res T
	row := qb.db.QueryRow(ctx, sql, bindings...)
	err := row.Scan(&res)
	if err != nil {
		return res, fmt.Errorf(
			"failed executing avg aggregate scan -> %w",
			err,
		)
	}
	return res, nil
}

// Sum calculates the sum value of a column.
func (qb *QueryBuilder[Model, Mutator]) Sum[T any](
	ctx context.Context,
	column interface {
		contract.Column[Model]
		BindType() T
	},
) (T, error) {
	cloned := qb.Clone()
	cloned.aggregate = &contract.AggregateState{
		Function: contract.AggSum,
		Column:   column.ColumnName(),
	}
	sql, bindings := qb.compiler.CompileSelect(cloned)
	var res T
	row := qb.db.QueryRow(ctx, sql, bindings...)
	err := row.Scan(&res)
	if err != nil {
		return res, fmt.Errorf(
			"failed executing sum aggregate scan -> %w",
			err,
		)
	}
	return res, nil
}
