package mysql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"example.com/user-api/internal/auth"
	"example.com/user-api/internal/domain"
	mysqlDriver "github.com/go-sql-driver/mysql"
)

// CreateAccount uses one SQL transaction so the account and its audit event
// either both commit or both roll back.
func(r *UserRepository)CreateAccount(ctx context.Context,name,email,passwordHash string)(domain.User,error){
	tx,err:=r.db.BeginTx(ctx,nil)
	if err!=nil{return domain.User{},fmt.Errorf("begin account transaction: %w",err)}
	defer tx.Rollback()

	result,err:=tx.ExecContext(ctx,"INSERT INTO users(name,email,password_hash) VALUES(?,?,?)",name,email,passwordHash)
	if err!=nil {var mysqlErr *mysqlDriver.MySQLError;if errors.As(err,&mysqlErr)&&mysqlErr.Number==1062{return domain.User{},auth.ErrEmailExists};return domain.User{},fmt.Errorf("insert account: %w",err)}
	id,err:=result.LastInsertId();if err!=nil{return domain.User{},fmt.Errorf("account insert id: %w",err)}
	if _,err:=tx.ExecContext(ctx,"INSERT INTO account_events(user_id,event_type) VALUES(?,?)",id,"account_registered");err!=nil{return domain.User{},fmt.Errorf("insert account event: %w",err)}
	if err:=tx.Commit();err!=nil{return domain.User{},fmt.Errorf("commit account transaction: %w",err)}
	return r.GetByID(ctx,id)
}

func(r *UserRepository)FindAccountByEmail(ctx context.Context,email string)(auth.Account,error){
	var account auth.Account
	err:=r.db.QueryRowContext(ctx,"SELECT id,name,email,password_hash FROM users WHERE email=?",email).Scan(&account.ID,&account.Name,&account.Email,&account.PasswordHash)
	if errors.Is(err,sql.ErrNoRows){return auth.Account{},auth.ErrInvalidCredentials}
	if err!=nil{return auth.Account{},fmt.Errorf("find account: %w",err)}
	return account,nil
}
