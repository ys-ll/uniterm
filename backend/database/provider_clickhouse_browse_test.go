package database

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"io"
	"strings"
	"testing"
)

// fakeClickHouse stands in for a server holding table t (k, c, s). It answers
// the system.columns lookups and, like clickhouse-go, fails a data query that
// would return raw aggregate states.
type fakeClickHouse struct {
	aggregates []string
	query      string
}

func (f *fakeClickHouse) Connect(context.Context) (driver.Conn, error) { return f, nil }
func (f *fakeClickHouse) Driver() driver.Driver                        { return nil }
func (f *fakeClickHouse) Prepare(string) (driver.Stmt, error)          { return nil, driver.ErrSkip }
func (f *fakeClickHouse) Begin() (driver.Tx, error)                    { return nil, driver.ErrSkip }
func (f *fakeClickHouse) Close() error                                 { return nil }

func (f *fakeClickHouse) ExecContext(context.Context, string, []driver.NamedValue) (driver.Result, error) {
	return driver.ResultNoRows, nil
}

func (f *fakeClickHouse) QueryContext(_ context.Context, query string, _ []driver.NamedValue) (driver.Rows, error) {
	switch {
	case strings.Contains(query, "is_in_primary_key"):
		return &fakeNameRows{names: []string{"k", "c", "s"}}, nil
	case strings.Contains(query, "system.columns"):
		return &fakeNameRows{names: f.aggregates}, nil
	case strings.Contains(query, "system.data_skipping_indices"):
		return &fakeNameRows{}, nil
	}
	f.query = query
	if len(f.aggregates) > 0 && !strings.Contains(query, "finalizeAggregation(") {
		return nil, errors.New(`clickhouse: unsupported column type "AggregateFunction(count)"`)
	}
	return &fakeNameRows{}, nil
}

type fakeNameRows struct{ names []string }

func (r *fakeNameRows) Columns() []string { return []string{"name"} }
func (r *fakeNameRows) Close() error      { return nil }
func (r *fakeNameRows) Next(dest []driver.Value) error {
	if len(r.names) == 0 {
		return io.EOF
	}
	dest[0], r.names = r.names[0], r.names[1:]
	return nil
}

func TestClickHouseBrowseAggregateColumns(t *testing.T) {
	const finalized = `SELECT * REPLACE (finalizeAggregation("c") AS "c", finalizeAggregation("s") AS "s") FROM "t"`
	aggregates := []string{"c", "s"}
	for _, test := range []struct {
		name       string
		aggregates []string
		opts       BrowseOptions
		want       string
	}{
		{"no aggregate columns", nil, BrowseOptions{Limit: 10}, `SELECT * FROM "t" LIMIT 11 OFFSET 0`},
		{"aggregate columns", aggregates, BrowseOptions{Limit: 10}, finalized + ` LIMIT 11 OFFSET 0`},
		{
			"sort on a plain column", aggregates,
			BrowseOptions{Sorts: []TableSort{{Column: "k"}}, Limit: 10},
			finalized + ` ORDER BY "k" ASC LIMIT 11 OFFSET 0`,
		},
		{
			"sort on an aggregate column", aggregates,
			BrowseOptions{Sorts: []TableSort{{Column: "s", Desc: true}}, Limit: 10},
			`SELECT * FROM (` + finalized + `) ORDER BY "s" DESC LIMIT 11 OFFSET 0`,
		},
		{
			"filter on an aggregate column", aggregates,
			BrowseOptions{Filters: []TableFilter{{Column: "c", Op: "equals", Value: "5"}}, Limit: 10},
			`SELECT * FROM (` + finalized + `) WHERE "c" = ? LIMIT 11 OFFSET 0`,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			fake := &fakeClickHouse{aggregates: test.aggregates}
			db := sql.OpenDB(fake)
			defer db.Close()
			if _, err := BrowseTable(&clickHouseProvider{}, db, "db", "t", test.opts); err != nil {
				t.Fatal(err)
			}
			if fake.query != test.want {
				t.Errorf("query = %s\nwant    %s", fake.query, test.want)
			}
		})
	}
}

func TestClickHouseGeneratedQueryAggregateColumns(t *testing.T) {
	db := sql.OpenDB(&fakeClickHouse{aggregates: []string{"c"}})
	defer db.Close()
	p := &clickHouseProvider{}
	got := RewriteTableQuery(p, db, "db", "t", p.DefaultTableQuery("db", "t", 10, 20))
	want := `SELECT * REPLACE (finalizeAggregation("c") AS "c") FROM "t" LIMIT 10 OFFSET 20`
	if got != want {
		t.Errorf("query = %s\nwant    %s", got, want)
	}
}
