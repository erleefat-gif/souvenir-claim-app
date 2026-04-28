package db

import (
	"database/sql"
	"fmt"
	"log"
	"souvenir-claim-app/internal/config"
	"time"

	_ "github.com/go-sql-driver/mysql"
)

func InitMySQL(cfg config.MysqlConfig) (*sql.DB, error) {
	dsn := fmt.Sprintf("%s:%s@tcp(%s)/%s?charset=utf8mb4&parseTime=True&loc=Local",
		cfg.User, cfg.Password, cfg.Host, cfg.Database)

	db, err := sql.Open("mysql", dsn)
	if err != nil {
		return nil, fmt.Errorf("mysql connection failed: %v", err)
	}

	// 配置连接池
	db.SetMaxOpenConns(100)
	db.SetMaxIdleConns(10)
	db.SetConnMaxLifetime(time.Hour)

	if err := db.Ping(); err != nil {
		return nil, fmt.Errorf("mysql ping failed: %v", err)
	}

	log.Printf("MySQL connected successfully. Version: %s", getVersion(db))
	return db, nil
}

func getVersion(db *sql.DB) string {
	var version string
	row := db.QueryRow("SELECT VERSION()")
	if err := row.Scan(&version); err != nil {
		return "unknown"
	}
	return version
}
