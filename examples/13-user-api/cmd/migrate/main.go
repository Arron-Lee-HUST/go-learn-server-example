// Command migrate applies pending MySQL schema migrations as a one-off job.
// Production deployments should run this command once before rolling out API replicas.
package main

import (
	"context"
	"database/sql"
	"log"
	"os"
	"time"

	mysqlrepo "example.com/user-api/internal/repository/mysql"
	_ "github.com/go-sql-driver/mysql"
)

func main() {
	dsn:=os.Getenv("MYSQL_DSN")
	if dsn=="" { log.Fatal("MYSQL_DSN is required") }
	db,err:=sql.Open("mysql",dsn)
	if err!=nil { log.Fatalf("open MySQL: %v",err) }
	defer db.Close()
	ctx,cancel:=context.WithTimeout(context.Background(),30*time.Second)
	defer cancel()
	if err:=db.PingContext(ctx);err!=nil { log.Fatalf("connect MySQL: %v",err) }
	if err:=mysqlrepo.Migrate(ctx,db);err!=nil { log.Fatalf("apply migrations: %v",err) }
	log.Print("database migrations are up to date")
}
