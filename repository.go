package lorm

import (
	"context"
	"errors"
	"fmt"

	"github.com/yvvlee/lorm/builder"
)

// Repository provides common CRUD helpers for writable table T.
// Construct it with Engine.Repository; the zero value is not usable.
type Repository[T Table] struct {
	engine          *Engine
	primaryKey      string
	primaryKeyCount int
}

// Repository creates common CRUD helpers for pointer table P.
func (e *Engine) Repository[P TablePointer[M], M any]() *Repository[P] {
	r := &Repository[P]{engine: e}
	if err := r.init(); err != nil {
		panic(err)
	}
	return r
}

func (r *Repository[T]) init() error {
	var model T
	descriptor := model.LormModelDescriptor()
	if descriptor == nil {
		return errors.New("lorm.Engine.Repository() model descriptor is nil")
	}
	r.primaryKeyCount = len(descriptor.PrimaryKeys)
	if r.primaryKeyCount == 1 {
		r.primaryKey = descriptor.PrimaryKeys[0]
	}
	return nil
}

// Engine exposes the pool owner for custom repository queries.
// Parameters: none.
// Returns: the engine supplied by Engine.Repository.
// Throws: none.
func (r *Repository[T]) Engine() *Engine {
	return r.engine
}

// QueryStmt creates an independent SELECT statement for this repository's model.
// Parameters: none; the model type is inherited from the repository.
// Returns: a new statement using the repository's engine.
// Throws: none.
func (r *Repository[T]) QueryStmt() *SelectStmt[T] {
	return newSelectStmt[T](r.engine)
}

// InsertStmt creates an independent INSERT statement for this repository's table.
// Parameters: none; the table type is inherited from the repository.
// Returns: a new statement using the repository's engine.
// Throws: none.
func (r *Repository[T]) InsertStmt() *InsertStmt[T] {
	return newInsertStmt[T](r.engine)
}

// UpdateStmt creates an independent UPDATE statement for this repository's table.
// Parameters: none; the table type is inherited from the repository.
// Returns: a new statement using the repository's engine.
// Throws: none.
func (r *Repository[T]) UpdateStmt() *UpdateStmt[T] {
	return newUpdateStmt[T](r.engine)
}

// DeleteStmt creates an independent DELETE statement for this repository's table.
// Parameters: none; the table type is inherited from the repository.
// Returns: a new statement using the repository's engine.
// Throws: none.
func (r *Repository[T]) DeleteStmt() *DeleteStmt[T] {
	return r.engine.Delete[T]()
}

// Get loads a row by its single-column primary key.
func (r *Repository[T]) Get(ctx context.Context, id any) (T, error) {
	var t T
	if r.primaryKeyCount != 1 {
		return t, errors.New("lorm.Repository.Get() only supports tables with single-column primary keys")
	}
	return r.GetByField(ctx, r.primaryKey, id)
}

// GetByField loads the first row matching field = value.
func (r *Repository[T]) GetByField(ctx context.Context, field string, value any) (T, error) {
	model, _, err := r.QueryStmt().
		Where(builder.Eq{field: value}).
		Get(ctx)
	return model, err
}

// Lock loads a row by primary key and appends FOR UPDATE when supported.
func (r *Repository[T]) Lock(ctx context.Context, id any) (T, error) {
	var t T
	if r.primaryKeyCount != 1 {
		return t, errors.New("lorm.Repository.Lock() only supports tables with single-column primary keys")
	}
	return r.LockByField(ctx, r.primaryKey, id)
}

// LockByField loads the first row matching field = value and locks it for update.
func (r *Repository[T]) LockByField(ctx context.Context, field string, value any) (T, error) {
	var t T
	if !r.engine.SupportsForUpdate() {
		return t, fmt.Errorf("lorm.Repository.LockByField() does not support FOR UPDATE for driver %q", r.engine.DriverName())
	}
	if !r.engine.isTransactionSession(ctx) {
		return t, errors.New("lorm.Repository.LockByField() requires a transaction session")
	}
	model, _, err := r.QueryStmt().
		Where(builder.Eq{field: value}).
		Suffix("FOR UPDATE").
		Get(ctx)
	return model, err
}

// Exist reports whether a row with the given primary key exists.
func (r *Repository[T]) Exist(ctx context.Context, id any) (bool, error) {
	if r.primaryKeyCount != 1 {
		return false, errors.New("lorm.Repository.Exist() only supports tables with single-column primary keys")
	}
	return r.ExistByField(ctx, r.primaryKey, id)
}

// ExistByField reports whether any row matches field = value.
func (r *Repository[T]) ExistByField(ctx context.Context, field string, value any) (bool, error) {
	return r.QueryStmt().
		Where(builder.Eq{field: value}).
		Exist(ctx)
}

// Update updates model using its primary key fields.
func (r *Repository[T]) Update(ctx context.Context, model T) (rowsAffected int64, err error) {
	if r.primaryKeyCount == 0 {
		return 0, errors.New("lorm.Repository.Update() requires tables with at least one primary key")
	}
	return r.UpdateStmt().SetModel(model).Exec(ctx)
}

// UpdateMap updates the row identified by id with the provided column values.
func (r *Repository[T]) UpdateMap(ctx context.Context, id any, data map[string]any) (rowsAffected int64, err error) {
	return r.UpdateStmt().
		ID(id).
		SetMap(data).
		Exec(ctx)
}

// Insert inserts a model.
func (r *Repository[T]) Insert(ctx context.Context, model T) (rowsAffected int64, err error) {
	return r.InsertStmt().AddModel(model).Exec(ctx)
}

// InsertAll inserts models in one batch.
func (r *Repository[T]) InsertAll(ctx context.Context, models []T) (rowsAffected int64, err error) {
	return r.InsertStmt().AddModels(models...).Exec(ctx)
}

// InsertIgnore inserts a model while ignoring duplicate conflicts when supported.
func (r *Repository[T]) InsertIgnore(ctx context.Context, model T) (rowsAffected int64, err error) {
	return r.InsertStmt().Ignore().AddModel(model).Exec(ctx)
}

// InsertIgnoreAll inserts models while ignoring duplicate conflicts when supported.
func (r *Repository[T]) InsertIgnoreAll(ctx context.Context, models []T) (rowsAffected int64, err error) {
	return r.InsertStmt().Ignore().AddModels(models...).Exec(ctx)
}

// Delete deletes a row by its single-column primary key.
func (r *Repository[T]) Delete(ctx context.Context, id any) (rowsAffected int64, err error) {
	if r.primaryKeyCount != 1 {
		return 0, errors.New("lorm.Repository.Delete() only supports tables with single-column primary keys")
	}
	return r.DeleteByField(ctx, r.primaryKey, id)
}

// DeleteByField deletes rows matching field = value.
func (r *Repository[T]) DeleteByField(ctx context.Context, field string, value any) (rowsAffected int64, err error) {
	return r.DeleteStmt().
		Where(builder.Eq{field: value}).
		Exec(ctx)
}
