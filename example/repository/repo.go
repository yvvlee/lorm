package main

import (
	"context"

	"github.com/yvvlee/lorm"
)

type UserRepository struct {
	*lorm.Repository[*User]
}

func NewUserRepository(engine *lorm.Engine) *UserRepository {
	return &UserRepository{
		Repository: engine.Repository[*User](),
	}
}

func (r *UserRepository) ListAdults(ctx context.Context, minAge int) ([]*User, error) {
	cols := User_Cols()
	return r.QueryStmt().
		Gte(cols.Age(), minAge).
		Asc(cols.ID()).
		Find(ctx)
}
