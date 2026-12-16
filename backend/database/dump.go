package database

import (
	"context"
	"database/sql"
	"strings"
)

// DumpTable produces SQL text for a table through the provider's dialect:
// an optional structure section (DROP guard plus CREATE statement) and an
// optional data section (INSERT statements for every row). The facade owns
// the export envelope and the row streaming; the dialect owns every
// statement and literal the text contains — structure extraction, the dump
// column list, and per-cell literal rendering.
func DumpTable(p Provider, db *sql.DB, dbName, tableName string, opts DumpOptions) (string, error) {
	d := p.Dialect()
	if v, ok := d.GetCapabilities()["supportsDump"].(bool); ok && !v {
		return "", &errDumpUnsupported{dbType: d.Name()}
	}

	ctx := context.Background()
	conn, err := db.Conn(ctx)
	if err != nil {
		return "", err
	}
	defer conn.Close()

	if err := d.PrepareConn(conn, dbName); err != nil {
		return "", err
	}

	var b strings.Builder
	tableRef := d.DumpTableRef(dbName, tableName)

	if opts.Structure {
		structure, derr := d.BuildDumpStructure(conn, dbName, tableName)
		if derr != nil {
			return "", derr
		}
		if structure != "" {
			b.WriteString("--\n-- Structure for " + tableName + "\n--\n")
			b.WriteString(structure)
			b.WriteString("\n")
		}
	}

	if opts.Data {
		cols, colTypes, derr := d.BuildDumpColumns(conn, dbName, tableName)
		if derr != nil {
			return "", derr
		}
		if len(cols) > 0 {
			b.WriteString("--\n-- Data for " + tableName + "\n--\n")
			colList := make([]string, len(cols))
			for i, c := range cols {
				colList[i] = d.Quote(c)
			}
			prefix := "INSERT INTO " + tableRef + " (" + strings.Join(colList, ", ") + ") VALUES "

			rows, err := conn.QueryContext(ctx, "SELECT "+strings.Join(colList, ", ")+" FROM "+tableRef)
			if err != nil {
				return "", err
			}
			defer rows.Close()

			for rows.Next() {
				vals := make([]any, len(cols))
				ptrs := make([]any, len(cols))
				for i := range vals {
					ptrs[i] = &vals[i]
				}
				if err := rows.Scan(ptrs...); err != nil {
					return "", err
				}
				b.WriteString(prefix)
				b.WriteByte('(')
				for i, v := range vals {
					if i > 0 {
						b.WriteString(", ")
					}
					token := ""
					if i < len(colTypes) {
						token = colTypes[i]
					}
					b.WriteString(d.BuildDumpValue(token, v))
				}
				b.WriteString(");\n")
			}
			if err := rows.Err(); err != nil {
				return "", err
			}
			b.WriteByte('\n')
		}
	}

	return b.String(), nil
}

// genericDumpValue renders a scanned cell as a generic SQL literal — the
// fallback for dialects without family-specific rendering rules (db2).
func genericDumpValue(v any) string {
	if v == nil {
		return "NULL"
	}
	switch val := v.(type) {
	case []byte:
		return "x'" + hexLower(val) + "'"
	case string:
		return quotedString(val)
	case bool:
		if val {
			return "1"
		}
		return "0"
	default:
		return scanToString(val)
	}
}

// dumpColumnsFromEmptySelect reads a table's column list through a zero-row
// SELECT — for families whose dump column metadata has no portable catalog
// query (trino, hive, sybase). The returned type tokens are empty because the
// generic literal rendering is type-independent.
func dumpColumnsFromEmptySelect(db execer, ref string) ([]string, []string, error) {
	rows, err := db.QueryContext(context.Background(), "SELECT * FROM "+ref+" WHERE 1 = 0")
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	cols, err := rows.Columns()
	if err != nil {
		return nil, nil, err
	}
	return cols, make([]string, len(cols)), nil
}
