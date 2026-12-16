package store

import (
	"database/sql"
	"errors"
	"net/url"
	"strings"
	"time"

	"github.com/go-sql-driver/mysql"
	"github.com/zondaf12/daily-newspaper/internal/env"
)

// Open connects using DATABASE_URL (or Railway's MYSQL_URL), given as mysql://user:pass@host:port/db.
func Open() (*sql.DB, error) {
	config, err := configFromEnv()
	if err != nil {
		return nil, err
	}
	return openWith(config)
}

// OpenForMigrations allows several statements per query, which migration files may need.
func OpenForMigrations() (*sql.DB, error) {
	config, err := configFromEnv()
	if err != nil {
		return nil, err
	}
	config.MultiStatements = true
	return openWith(config)
}

func openWith(config *mysql.Config) (*sql.DB, error) {
	connector, err := mysql.NewConnector(config)
	if err != nil {
		return nil, errors.New("the database URL could not be turned into a MySQL config")
	}
	db := sql.OpenDB(connector)
	db.SetMaxOpenConns(10)
	db.SetConnMaxIdleTime(time.Minute)
	return db, nil
}

func configFromEnv() (*mysql.Config, error) {
	rawURL := env.String("DATABASE_URL", env.String("MYSQL_URL", ""))
	if rawURL == "" {
		return nil, errors.New("DATABASE_URL is not set")
	}
	return parseDatabaseURL(rawURL)
}

func parseDatabaseURL(rawURL string) (*mysql.Config, error) {
	// url.Parse errors quote the input, and the input holds the password.
	parsed, err := url.Parse(rawURL)
	if err != nil || parsed.Scheme != "mysql" || parsed.Host == "" {
		return nil, errors.New("DATABASE_URL is not a mysql:// URL")
	}
	config := mysql.NewConfig()
	config.Net = "tcp"
	config.Addr = parsed.Host
	if parsed.Port() == "" {
		config.Addr = parsed.Host + ":3306"
	}
	config.User = parsed.User.Username()
	config.Passwd, _ = parsed.User.Password()
	config.DBName = strings.TrimPrefix(parsed.Path, "/")
	config.ParseTime = true
	config.Loc = time.UTC
	config.TLSConfig = "preferred"
	return config, nil
}
