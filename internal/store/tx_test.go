package store

import (
	"context"
	"database/sql"
	"errors"
	"runtime"
	"testing"
)

// TestInTxCommitAfterCancelKeepsCancellation 确认上下文在事务体结束后被取消、事务已被后台回滚时，提交错误仍包含 context.Canceled。
func TestInTxCommitAfterCancelKeepsCancellation(t *testing.T) {
	db := openFresh(t, nil)
	ctx, cancel := context.WithCancel(context.Background())
	err := db.inTx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `UPDATE "platforms" SET "name" = "name"`); err != nil {
			return err
		}
		cancel()
		for {
			_, err := tx.Exec(`SELECT 1`)
			if errors.Is(err, sql.ErrTxDone) {
				return nil
			}
			runtime.Gosched()
		}
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("inTx error = %v, want one wrapping context.Canceled", err)
	}
}

// TestInTxCommitWithoutCancelSucceeds 确认上下文未取消时事务照常提交。
func TestInTxCommitWithoutCancelSucceeds(t *testing.T) {
	db := openFresh(t, nil)
	if err := db.inTx(context.Background(), func(tx *sql.Tx) error {
		_, err := tx.Exec(`UPDATE "platforms" SET "name" = "name"`)
		return err
	}); err != nil {
		t.Fatalf("inTx: %v", err)
	}
}
