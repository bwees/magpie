package db

import (
	"context"

	"gorm.io/gorm"
)

// transaction is the open write transaction that Write puts in ctx.
type transaction struct {
	conn *gorm.DB
	// afterCommit runs once the transaction commits.
	afterCommit []func()
}

type transactionKey struct{}

func transactionFrom(ctx context.Context) *transaction {
	tx, _ := ctx.Value(transactionKey{}).(*transaction)
	return tx
}

// Tx is the write transaction in ctx. Outside DB.Write, each of its queries fails with ErrNotInWrite.
func Tx(ctx context.Context) *gorm.DB {
	if tx := transactionFrom(ctx); tx != nil {
		return tx.conn.WithContext(ctx)
	}
	return &gorm.DB{Config: &gorm.Config{}, Error: ErrNotInWrite}
}

// AfterCommit runs fn once the transaction in ctx commits. A rolled-back transaction never runs it.
// fn must not block: it runs while the next writer waits.
func AfterCommit(ctx context.Context, fn func()) error {
	tx := transactionFrom(ctx)
	if tx == nil {
		return ErrNotInWrite
	}
	tx.afterCommit = append(tx.afterCommit, fn)
	return nil
}
