package trimsql_test

import (
	"context"
	"database/sql"
	"fmt"
	"testing"
	"time"

	_ "github.com/go-sql-driver/mysql"
	"github.com/matrixorigin/matrixone/pkg/embed"
	"github.com/stretchr/testify/require"
)

func TestTrimSQL(t *testing.T) {
	defer func() { require.NoError(t, embed.CloseSingleCNBaseClusterTests()) }()
	embed.RunSingleCNBaseClusterTests(t, func(cluster embed.Cluster) {
		cn, err := cluster.GetCNService(0)
		require.NoError(t, err)
		db, err := sql.Open("mysql", fmt.Sprintf("dump:111@tcp(127.0.0.1:%d)/", cn.GetServiceConfig().CN.Frontend.Port))
		require.NoError(t, err)
		defer db.Close()
		ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
		defer cancel()
		conn, err := db.Conn(ctx)
		require.NoError(t, err)
		defer conn.Close()
		exec := func(statement string) {
			t.Helper()
			_, err := conn.ExecContext(ctx, statement)
			require.NoError(t, err, statement)
		}
		exec("create database trim_regression")
		exec("use trim_regression")
		var overlap, repeated, same, separated string
		row := conn.QueryRowContext(ctx, "select trim(both '202' from '20202'), trim(both '202' from '20202202'), trim(both 'aa' from 'aaaaa'), trim(both '202' from '202x202')")
		require.NoError(t, row.Scan(&overlap, &repeated, &same, &separated))
		t.Logf("SQL TRIM results: %q, %q, %q, %q", overlap, repeated, same, separated)
		t.Run("literals", func(t *testing.T) {
			require.Equal(t, []string{"02", "02", "a", "x"}, []string{overlap, repeated, same, separated})
		})
		for _, typ := range []string{"varchar(20)", "char(20)", "text", "varbinary(20)"} {
			t.Run(typ, func(t *testing.T) {
				exec("drop table if exists t1")
				exec("create table t1(a " + typ + ", b varchar(20) generated always as (trim(both '202' from a)) stored, check (trim(both '202' from a) <> '02'))")
				exec("insert into t1(a) values('20202')")
				var stored, queried string
				row := conn.QueryRowContext(ctx, "select b, trim(both '202' from a) as trimmed from t1")
				require.NoError(t, row.Scan(&stored, &queried))
				cols, err := conn.QueryContext(ctx, "select b, trim(both '202' from a) from t1")
				require.NoError(t, err)
				defer cols.Close()
				meta, err := cols.ColumnTypes()
				require.NoError(t, err)
				t.Logf("SQL stored/query: %q / %q; columns %s (%s), %s (%s)",
					stored, queried, meta[0].Name(), meta[0].DatabaseTypeName(), meta[1].Name(), meta[1].DatabaseTypeName())
				require.Equal(t, "20", stored)
				require.Equal(t, "02", queried)
			})
		}
	})
}
