package mysql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"sync"
	"testing"
	"time"

	"example.com/user-api/internal/domain"
	"example.com/user-api/internal/service"
	_ "github.com/go-sql-driver/mysql"
)

func TestMySQLUserRepositoryIntegration(t *testing.T) {
	dsn:=os.Getenv("MYSQL_TEST_DSN")
	if dsn=="" { t.Skip("set MYSQL_TEST_DSN to run MySQL integration tests") }
	db,err:=sql.Open("mysql",dsn);if err!=nil{t.Fatal(err)}
	defer db.Close()
	ctx,cancel:=context.WithTimeout(context.Background(),10*time.Second);defer cancel()
	if err:=db.PingContext(ctx);err!=nil{t.Fatal(err)}
	if err:=Migrate(ctx,db);err!=nil{t.Fatal(err)}
	if err:=Migrate(ctx,db);err!=nil{t.Fatalf("migration should be repeatable: %v",err)}

	var applied int
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM schema_migrations").Scan(&applied); err != nil { t.Fatal(err) }
	if applied != 3 { t.Fatalf("applied migrations=%d want 3", applied) }
	// A newer schema version must never be silently ignored by an older binary.
	if _,err:=db.ExecContext(ctx,"INSERT INTO schema_migrations(version,name) VALUES(?,?)",999,"future_schema");err!=nil{t.Fatal(err)}
	if err:=Migrate(ctx,db);err==nil{t.Fatal("expected unknown migration version to be rejected")}
	if _,err:=db.ExecContext(ctx,"DELETE FROM schema_migrations WHERE version=?",999);err!=nil{t.Fatal(err)}
	if err := RollbackLast(ctx, db); err != nil { t.Fatalf("rollback account event migration: %v", err) }
	if err := RollbackLast(ctx, db); err != nil { t.Fatalf("rollback password migration: %v", err) }
	var columnCount int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM information_schema.columns
		WHERE table_schema = DATABASE() AND table_name = 'users' AND column_name = 'password_hash'`).Scan(&columnCount); err != nil { t.Fatal(err) }
	if columnCount != 0 { t.Fatal("password_hash should be removed by rollback") }
	if err := Migrate(ctx, db); err != nil { t.Fatalf("reapply rolled-back migrations: %v", err) }
	repo:=NewUserRepository(db)

	// Force the audit insert to fail after the user INSERT; the transaction
	// must roll back the earlier user row as well.
	triggerSQL := "CREATE TRIGGER test_reject_account_event BEFORE INSERT ON account_events FOR EACH ROW SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT = 'forced audit failure'"
	if _,err:=db.ExecContext(ctx,triggerSQL);err!=nil{t.Fatalf("create failure trigger: %v",err)}
	rollbackEmail:=fmt.Sprintf("rollback-%d@example.com",time.Now().UnixNano())
	if _,err:=repo.CreateAccount(ctx,"Rollback",rollbackEmail,"test-hash");err==nil{t.Fatal("expected audit insert failure")}
	if _,err:=db.ExecContext(ctx,"DROP TRIGGER test_reject_account_event");err!=nil{t.Fatalf("drop failure trigger: %v",err)}
	var rolledBack int
	if err:=db.QueryRowContext(ctx,"SELECT COUNT(*) FROM users WHERE email=?",rollbackEmail).Scan(&rolledBack);err!=nil{t.Fatal(err)}
	if rolledBack!=0{t.Fatalf("user row survived failed audit insert: count=%d",rolledBack)}

	email:=fmt.Sprintf("integration-%d@example.com",time.Now().UnixNano())
	created,err:=repo.CreateAccount(ctx,"Integration",email,"test-bcrypt-hash")
	if err!=nil{t.Fatal(err)}
	defer db.ExecContext(context.Background(),"DELETE FROM users WHERE id = ?",created.ID)
	got,err:=repo.GetByID(ctx,created.ID);if err!=nil{t.Fatal(err)}
	if got.Email!=email{t.Fatalf("email=%q want %q",got.Email,email)}
	var events int
	if err:=db.QueryRowContext(ctx,"SELECT COUNT(*) FROM account_events WHERE user_id=?",created.ID).Scan(&events);err!=nil{t.Fatal(err)}
	if events!=1{t.Fatalf("account event count=%d want 1",events)}
	if _,err:=repo.Create(ctx,domain.User{Name:"Duplicate",Email:email});!errors.Is(err,service.ErrEmailExists){t.Fatalf("duplicate error=%v",err)}
	if err:=repo.Delete(ctx,created.ID);err!=nil{t.Fatal(err)}
	if _,err:=repo.GetByID(ctx,created.ID);err!=service.ErrNotFound{t.Fatalf("missing error=%v",err)}

	// The unique index, not an in-process mutex, must arbitrate concurrent duplicates.
	concurrentEmail:=fmt.Sprintf("concurrent-%d@example.com",time.Now().UnixNano())
	const workers=8
	var wg sync.WaitGroup
	var mu sync.Mutex
	successes,duplicates:=0,0
	for i:=0;i<workers;i++ { wg.Add(1); go func(){ defer wg.Done(); _,err:=repo.Create(ctx,domain.User{Name:"Concurrent",Email:concurrentEmail}); mu.Lock(); defer mu.Unlock(); if err==nil {successes++} else if errors.Is(err,service.ErrEmailExists) {duplicates++} else {t.Errorf("concurrent create: %v",err)} }() }
	wg.Wait()
	if successes!=1 || duplicates!=workers-1 { t.Fatalf("successes=%d duplicates=%d",successes,duplicates) }
	if _,err:=db.ExecContext(ctx,"DELETE FROM users WHERE email = ?",concurrentEmail);err!=nil {t.Fatal(err)}

	cancelled,cancel:=context.WithCancel(context.Background()); cancel()
	if _,err:=repo.GetByID(cancelled,created.ID);!errors.Is(err,context.Canceled) {t.Fatalf("cancelled query error=%v",err)}
	if err:=db.Close();err!=nil{t.Fatal(err)}
	if _,err:=repo.GetByID(context.Background(),created.ID);err==nil{t.Fatal("expected database-closed failure")}
}
