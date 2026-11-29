package repository

import (
	"os"
	"strings"
	"testing"

	"github.com/Tencent/WeKnora/internal/types"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

const wikiPostgresTestDSNEnv = "WEKNORA_REPOSITORY_TEST_POSTGRES_DSN"

var wikiJSONBColumns = []string{
	"aliases", "category_path", "source_refs", "chunk_refs",
	"in_links", "out_links", "page_metadata",
}

// setupWikiSnapshotPostgresDB 只在显式指定的测试库里建独立 schema，不复用业务表。
func setupWikiSnapshotPostgresDB(t *testing.T) *gorm.DB {
	t.Helper()
	dsn := os.Getenv(wikiPostgresTestDSNEnv)
	if dsn == "" {
		t.Skipf("set %s for PostgreSQL wiki tests", wikiPostgresTestDSNEnv)
	}
	admin, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
	require.NoError(t, err)
	adminSQL, err := admin.DB()
	require.NoError(t, err)
	schema := "wiki_snapshot_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	require.NoError(t, admin.Exec("CREATE SCHEMA "+schema).Error)
	t.Cleanup(func() {
		require.NoError(t, admin.Exec("DROP SCHEMA "+schema+" CASCADE").Error)
		require.NoError(t, adminSQL.Close())
	})

	db, err := gorm.Open(
		postgres.Open(appendSearchPath(dsn, schema)), &gorm.Config{},
	)
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, sqlDB.Close()) })
	require.NoError(t, db.AutoMigrate(&types.WikiPage{}, &types.WikiPageRevision{}))
	// 与正式 PostgreSQL 表一样使用 JSONB，覆盖其序列化格式差异。
	for _, column := range wikiJSONBColumns {
		require.NoError(t, db.Exec(
			"ALTER TABLE wiki_pages ALTER COLUMN "+column+
				" TYPE JSONB USING "+column+"::jsonb",
		).Error)
	}
	return db
}

func appendSearchPath(dsn string, schema string) string {
	separator := " "
	if strings.Contains(dsn, "://") {
		separator = "?"
		if strings.Contains(dsn, "?") {
			separator = "&"
		}
	}
	return dsn + separator + "search_path=" + schema
}
