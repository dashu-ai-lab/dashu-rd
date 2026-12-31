// Package dbconn 提供两个业务域各自独立的数据库连接与最小权限角色围栏。
// 不建立跨库连接、共享写角色或跨领域事务；驱动由组合根显式注册。
package dbconn

import (
	"database/sql"

	"github.com/dashu-ai-lab/dashu-rd/internal/platform/specconst"
)

// 连接池分档；容量与 SLA 仍按真实压测确认，不提前承诺生产数值。
const (
	MaxOpenConns = 8
	MaxIdleConns = 4
)

// Open 以已注册驱动打开单库连接，并核验运行角色与最小权限围栏一致。
func Open(driverName, dsn, role string) (*sql.DB, error) {
	if driverName == "" || dsn == "" || role == "" || !driverAvailable(driverName) {
		return nil, specconst.New(specconst.DatabaseDown)
	}
	db, err := sql.Open(driverName, dsn)
	if err != nil {
		return nil, specconst.Fail(specconst.DatabaseDown, err)
	}
	db.SetMaxOpenConns(MaxOpenConns)
	db.SetMaxIdleConns(MaxIdleConns)
	if err := db.Ping(); err != nil {
		_ = db.Close()
		return nil, specconst.Fail(specconst.DatabaseDown, err)
	}
	var current string
	if err := db.QueryRow("SELECT current_user").Scan(&current); err != nil {
		_ = db.Close()
		return nil, specconst.Fail(specconst.DatabaseDown, err)
	}
	if current != role {
		_ = db.Close()
		return nil, specconst.New(specconst.DatabaseDown)
	}
	return db, nil
}

// driverAvailable 检查驱动已由组合根注册，避免隐式回落内存夹具。
func driverAvailable(name string) bool {
	for _, registered := range sql.Drivers() {
		if registered == name {
			return true
		}
	}
	return false
}

// SchemaBaseline 返回本仓唯一 SQL 入口路径，评审稿只读对齐、不执行通配初始化。
func SchemaBaseline(domain string) string {
	return "database/" + domain + "/schema.sql"
}
