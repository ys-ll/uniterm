//go:build fluidui && !server && !android

package main

import (
	"fmt"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/fluidui"
	"github.com/wailsapp/wails/v3/pkg/fluidui/lucide"
	"github.com/ys-ll/uniterm/backend/database"
	"github.com/ys-ll/uniterm/backend/session"
)

// uiDBTab handles SQL databases, Redis/Valkey, MongoDB, and Elasticsearch in native FluidUI.
type uiDBTab struct {
	nui       *NativeUI
	tab       *uiTab
	kind      string // "sql", "redis", "mongodb", "elasticsearch"
	sessionID string

	databases            []string
	activeDB             string
	tables               []string
	activeTable          string
	queryText            string
	objectsGen, queryGen uint64
	resultCols           []string
	resultRows           [][]string
	statusMsg            string
	errMsg               string
}

func newUIDBTab(nui *NativeUI, tab *uiTab, kind string) *uiDBTab {
	defaultQuery := "SELECT 1;"
	switch kind {
	case "redis":
		defaultQuery = "*"
	case "mongodb":
		defaultQuery = "{}"
	case "elasticsearch":
		defaultQuery = `{"query": {"match_all": {}}}`
	}
	return &uiDBTab{
		nui:       nui,
		tab:       tab,
		kind:      kind,
		queryText: defaultQuery,
		statusMsg: nui.T("companion.connecting"),
	}
}

func (dt *uiDBTab) connect() {
	if dt.tab.Conn == nil {
		return
	}
	cfg := *dt.tab.Conn
	sessType := cfg.Type
	if dt.kind == "sql" {
		sessType = "database"
	}
	info, err := dt.nui.app.CreateSession(sessType, cfg)
	if err != nil {
		dt.nui.post(func() {
			dt.errMsg = err.Error()
			dt.statusMsg = dt.nui.T("sftp.error")
			dt.tab.Status = session.StatusError
			dt.nui.renderHeader()
			if dt.nui.activeTabID == dt.tab.ID {
				dt.nui.renderActiveTab()
			}
		})
		return
	}
	dt.nui.post(func() {
		dt.sessionID = info.ID
		if !dt.nui.attachSession(dt.tab, info) {
			return
		}
		dt.nui.renderHeader()
		dt.statusMsg = dt.nui.T("sidebar.connect")
	})
}

func (dt *uiDBTab) loadObjects() {
	if dt.sessionID == "" {
		return
	}

	dt.objectsGen++
	previousDB := dt.activeDB
	owner := dt
	snapshot := *dt
	snapshot.tables = nil
	go func() {
		dt := &snapshot
		dt.errMsg = ""

		switch dt.kind {
		case "sql":
			dbs, err := dt.nui.app.GetDatabases(dt.sessionID)
			if err != nil {
				dt.errMsg = err.Error()
			} else {
				dt.databases = dbs
				if dt.activeDB == "" && len(dbs) > 0 {
					if dt.tab.Conn != nil && dt.tab.Conn.DBName != "" {
						dt.activeDB = dt.tab.Conn.DBName
					} else {
						dt.activeDB = dbs[0]
					}
				}
				if dt.activeDB != "" {
					if tbls, err := dt.nui.app.GetTables(dt.sessionID, dt.activeDB); err == nil {
						dt.tables = dt.tables[:0]
						for _, t := range tbls {
							dt.tables = append(dt.tables, t.Name)
						}
					}
				}
			}
		case "redis":
			if scan, err := dt.nui.app.RedisScanKeys(dt.sessionID, dt.queryText, 0, 200); err == nil {
				dt.tables = dt.tables[:0]
				for _, k := range scan.Keys {
					dt.tables = append(dt.tables, k.Name)
				}
				dt.statusMsg = fmt.Sprintf("%d keys", len(scan.Keys))
			} else {
				dt.errMsg = err.Error()
			}
		case "mongodb":
			dbName := "admin"
			if dt.tab.Conn != nil && dt.tab.Conn.DBName != "" {
				dbName = dt.tab.Conn.DBName
			}
			dt.activeDB = dbName
			if cols, err := dt.nui.app.MongoListCollections(dt.sessionID, dbName); err == nil {
				dt.tables = cols
			} else {
				dt.errMsg = err.Error()
			}
		case "elasticsearch":
			if idx, err := dt.nui.app.EsListIndices(dt.sessionID); err == nil {
				dt.tables = dt.tables[:0]
				for _, i := range idx {
					dt.tables = append(dt.tables, i.Name)
				}
			} else {
				dt.errMsg = err.Error()
			}
		}
		dt.nui.post(func() {
			if dt.tab.closed || dt.tab.Status != session.StatusConnected || owner.objectsGen != dt.objectsGen || owner.activeDB != previousDB {
				return
			}
			owner.tables = dt.tables
			if dt.kind == "redis" {
				owner.statusMsg = dt.statusMsg
			} else if dt.kind == "elasticsearch" {
				owner.statusMsg = fmt.Sprintf("%d indices", len(dt.tables))
			}
			owner.databases = dt.databases
			owner.activeDB = dt.activeDB
			owner.errMsg = dt.errMsg

			if dt.nui.activeTabID == dt.tab.ID {
				dt.nui.renderActiveTab()
			}
		})
	}()
}

func (dt *uiDBTab) runQuery() {
	if dt.sessionID == "" {
		return
	}
	if dt.kind == "redis" {
		dt.loadObjects()
		return
	}
	dt.queryGen++
	previousDB := dt.activeDB
	owner := dt
	snapshot := *dt
	snapshot.tables = nil
	go func() {
		dt := &snapshot
		dt.errMsg = ""

		q := strings.TrimSpace(dt.queryText)
		if q == "" {
			return
		}
		dt.errMsg = ""
		switch dt.kind {
		case "sql":
			res, err := dt.nui.app.ExecuteQuery(dt.sessionID, dt.activeDB, q)
			if err != nil {
				dt.errMsg = err.Error()
			} else if res != nil {
				dt.setSQLResult(res)
			}

		case "mongodb":
			if dt.activeTable == "" {
				dt.errMsg = "Select a collection first"
			} else if res, err := dt.nui.app.MongoFind(dt.sessionID, dt.activeDB, dt.activeTable, q, 0, 100); err != nil {
				dt.errMsg = err.Error()
			} else if res != nil {
				dt.resultCols = []string{"Document"}
				dt.resultRows = nil
				for _, d := range res.Documents {
					dt.resultRows = append(dt.resultRows, []string{fmt.Sprint(d)})
				}
				dt.statusMsg = fmt.Sprintf("%d documents", len(res.Documents))
			}
		case "elasticsearch":
			if dt.activeTable == "" {
				dt.errMsg = "Select an index first"
			} else if res, err := dt.nui.app.EsSearch(dt.sessionID, dt.activeTable, q, 0, 100); err != nil {
				dt.errMsg = err.Error()
			} else if res != nil {
				dt.resultCols = []string{"Document"}
				dt.resultRows = nil
				for _, h := range res.Hits {
					dt.resultRows = append(dt.resultRows, []string{h})
				}
				dt.statusMsg = fmt.Sprintf("%d hits", res.Total)
			}
		}
		dt.nui.post(func() {
			if dt.tab.closed || owner.queryGen != dt.queryGen || owner.activeDB != previousDB {
				return
			}
			owner.resultRows = dt.resultRows
			owner.resultCols = dt.resultCols
			owner.statusMsg = dt.statusMsg
			owner.errMsg = dt.errMsg

			if dt.nui.activeTabID == dt.tab.ID {
				dt.nui.renderActiveTab()
			}
		})
	}()
}

func (dt *uiDBTab) setSQLResult(res *database.QueryResult) {
	dt.resultCols = make([]string, len(res.Columns))
	for i, c := range res.Columns {
		dt.resultCols[i] = c.Name
	}
	dt.resultRows = make([][]string, 0, len(res.Rows))
	for _, r := range res.Rows {
		row := make([]string, len(dt.resultCols))
		for i, colName := range dt.resultCols {
			cell := r[colName]
			if cell == nil {
				row[i] = "NULL"
			} else {
				row[i] = fmt.Sprint(cell)
			}
		}
		dt.resultRows = append(dt.resultRows, row)
	}
	dt.statusMsg = fmt.Sprintf("%d rows", len(res.Rows))
}

func (dt *uiDBTab) selectTable(name string) {
	dt.activeTable = name
	switch dt.kind {
	case "sql":
		if q, err := dt.nui.app.DBDefaultTableQuery(dt.sessionID, dt.activeDB, name, 100, 0); err == nil {
			dt.queryText = q
		} else {
			dt.queryText = fmt.Sprintf("SELECT * FROM %s LIMIT 100;", name)
		}
		dt.runQuery()
	case "redis":
		go func() {
			info, infoErr := dt.nui.app.RedisGetKeyInfo(dt.sessionID, name)
			var cols []string
			var rows [][]string
			var status, errMsg string
			keyType := "string"
			ttlStr := ""
			if infoErr == nil && info != nil {
				if info.Type != "" {
					keyType = strings.ToLower(info.Type)
				}
				ttlStr = fmt.Sprintf(" · TTL=%ds", info.TTL)
			}
			switch keyType {
			case "hash":
				entries, err := dt.nui.app.RedisGetHashAll(dt.sessionID, name)
				if err != nil {
					errMsg = err.Error()
				} else {
					cols = []string{"Field", "Value"}
					for _, e := range entries {
						rows = append(rows, []string{e.Field, e.Value})
					}
					status = fmt.Sprintf("hash (%d fields)%s", len(entries), ttlStr)
				}
			case "list":
				items, err := dt.nui.app.RedisGetListRange(dt.sessionID, name, 0, 199)
				if err != nil {
					errMsg = err.Error()
				} else {
					cols = []string{"Index", "Value"}
					for idx, it := range items {
						rows = append(rows, []string{fmt.Sprintf("%d", idx), it})
					}
					status = fmt.Sprintf("list (%d items)%s", len(items), ttlStr)
				}
			default:
				val, err := dt.nui.app.RedisGetString(dt.sessionID, name)
				if err != nil {
					errMsg = err.Error()
				} else {
					cols = []string{"Key", "Value"}
					rows = [][]string{{name, val}}
					status = keyType + ttlStr
				}
			}
			dt.nui.post(func() {
				if dt.tab.closed || dt.activeTable != name {
					return
				}
				dt.errMsg = errMsg
				if errMsg == "" {
					dt.resultCols = cols
					dt.resultRows = rows
					dt.statusMsg = status
				}
				if dt.nui.activeTabID == dt.tab.ID {
					dt.nui.renderActiveTab()
				}
			})
		}()
	case "mongodb", "elasticsearch":
		dt.runQuery()
	}
}

func (dt *uiDBTab) build() fluidui.Element {
	p := dt.nui.palette

	// Left schema/object tree panel
	var leftItems []fluidui.Element
	if dt.kind == "sql" && len(dt.databases) > 0 {
		var dbOpts []fluidui.SelectOption
		for _, db := range dt.databases {
			dbOpts = append(dbOpts, fluidui.SelectOption{Value: db, Label: db})
		}
		leftItems = append(leftItems,
			fluidui.NewSelect(fluidui.SelectProps{
				Value:   dt.activeDB,
				Options: dbOpts,
				OnChange: func(v string) {
					dt.activeDB = v
					dt.loadObjects()
				},
			}).ID("db-sel-"+dt.tab.ID).Width(fluidui.Percent(100)).Height(fluidui.Px(30)).NoShrink(),
		)
	}

	var objRows []fluidui.Element
	objectIcon, objectColor := lucide.Table, p.CatSQL
	switch dt.kind {
	case "redis":
		objectIcon, objectColor = lucide.KeyRound, p.CatNoSQL
	case "mongodb", "elasticsearch":
		objectIcon, objectColor = lucide.DatabaseZap, p.CatNoSQL
	}
	for i, tbl := range dt.tables {
		tName := tbl
		bg := p.BgTitlebar
		if dt.activeTable == tName {
			bg = p.BgActive
		}
		objRows = append(objRows,
			clickable(fluidui.FlexRow(
				fluidui.NewIcon(objectIcon, fluidui.IconOptions{Color: objectColor}).Width(fluidui.Px(14)).Height(fluidui.Px(14)).NoShrink(),
				fluidui.Text(tName).FontSize(12).Color(p.TextPrimary).Truncate(true).Grow(1),
			).ID(fmt.Sprintf("db-obj-%s-%d", dt.tab.ID, i)).
				Height(fluidui.Px(28)).NoShrink().Gap(6).Padding(4, 8, 4, 8).Align(fluidui.AlignCenter).Width(fluidui.Percent(100)).Radius(4).Background(fluidui.Solid(bg)), func() { dt.selectTable(tName) }),
		)
	}
	leftItems = append(leftItems,
		fluidui.NewScrollArea(fluidui.ScrollAreaProps{},
			fluidui.FlexColumn(objRows...).Gap(2).Fill(),
		).ID("db-obj-scroll-"+dt.tab.ID).Grow(1).Fill(),
	)

	leftPanel := fluidui.FlexColumn(leftItems...).
		Gap(8).Padding(8).Width(fluidui.Px(220)).NoShrink().
		Background(fluidui.Solid(p.BgTitlebar)).Border(1, fluidui.Solid(p.BorderSubtle))

	// Right query editor + result grid
	queryProp := fluidui.NewProperty(dt.queryText)
	editorBar := fluidui.FlexRow(
		fluidui.NewButton(dt.nui.T("db.execute"), fluidui.ButtonProps{
			Variant: fluidui.Default,
			Icons:   fluidui.IconSlots{Leading: lucide.Play, Options: fluidui.IconOptions{}},
			OnClick: func() {
				dt.queryText = queryProp.Get()
				dt.runQuery()
			},
		}).ID("db-run-"+dt.tab.ID).Height(fluidui.Px(28)),
		fluidui.NewButton("Schema", fluidui.ButtonProps{
			Variant:  fluidui.Secondary,
			Disabled: dt.kind != "sql" || dt.activeTable == "",
			OnClick: func() {
				dbName, tblName := dt.activeDB, dt.activeTable
				go func() {
					sc, err := dt.nui.app.GetTableSchema(dt.sessionID, dbName, tblName)
					var cols []string
					var rows [][]string
					var status, errMsg string
					if err != nil {
						errMsg = err.Error()
					} else if sc != nil {
						cols = []string{"Column", "Type", "Nullable", "Key", "Default"}
						for _, c := range sc.Columns {
							rows = append(rows, []string{c.Name, c.Type, fmt.Sprint(c.Nullable), fmt.Sprint(c.IsPrimary), c.DefaultVal})
						}
						status = fmt.Sprintf("%d columns", len(sc.Columns))
					}
					dt.nui.post(func() {
						if dt.tab.closed {
							return
						}
						dt.errMsg = errMsg
						if errMsg == "" && len(cols) > 0 {
							dt.resultCols = cols
							dt.resultRows = rows
							dt.statusMsg = status
						}
						if dt.nui.activeTabID == dt.tab.ID {
							dt.nui.renderActiveTab()
						}
					})
				}()
			},
		}).ID("db-schema-"+dt.tab.ID).Height(fluidui.Px(28)),
		fluidui.NewButton(dt.nui.T("common.delete"), fluidui.ButtonProps{
			Variant:  fluidui.Destructive,
			Disabled: dt.kind != "redis" || dt.activeTable == "",
			OnClick: func() {
				keyName := dt.activeTable
				dt.nui.confirmAction(dt.nui.T("common.delete"), keyName, func() {
					go func() {
						if err := dt.nui.app.RedisDeleteKey(dt.sessionID, keyName); err != nil {
							dt.nui.toast(dt.nui.T("common.delete"), err.Error(), fluidui.Destructive)
							return
						}
						dt.nui.post(func() {
							dt.activeTable = ""
							dt.resultCols = nil
							dt.resultRows = nil
							dt.loadObjects()
						})
					}()
				})
			},
		}).ID("db-del-key-"+dt.tab.ID).Height(fluidui.Px(28)),
		fluidui.NewButton(dt.nui.T("common.refresh"), fluidui.ButtonProps{
			Variant: fluidui.Ghost,
			Icons:   fluidui.IconSlots{Leading: lucide.RefreshCw, Options: fluidui.IconOptions{}},
			OnClick: func() { dt.loadObjects() },
		}).ID("db-refresh-"+dt.tab.ID).Height(fluidui.Px(28)),
		fluidui.FlexRow().Grow(1),
		fluidui.Text(dt.statusMsg).FontSize(11).Color(p.TextMuted),
	).Gap(6).Padding(6, 10, 6, 10).Align(fluidui.AlignCenter).Background(fluidui.Solid(p.BgElevated)).NoShrink()

	editor := fluidui.Textarea().
		ID("db-query-input-" + dt.tab.ID).
		BindValue(queryProp).
		Placeholder("SQL / Filter / Pattern...").
		Height(fluidui.Px(88)).
		NoShrink()

	var resultEls []fluidui.Element
	var resultContentW float64
	if dt.errMsg != "" {
		resultEls = append(resultEls, fluidui.Text(dt.errMsg).Color(p.Error).Padding(12))
	} else if len(dt.resultCols) > 0 {
		const colW = 140.0
		resultContentW = float64(len(dt.resultCols))*colW + float64(max(0, len(dt.resultCols)-1))*8 + 20
		var hdrCells []fluidui.Element
		for _, col := range dt.resultCols {
			hdrCells = append(hdrCells, fluidui.Text(col).FontSize(11).Weight(600).Color(p.TextMuted).Truncate(true).Width(fluidui.Px(colW)).NoShrink())
		}
		resultEls = append(resultEls, fluidui.FlexRow(hdrCells...).Gap(8).Padding(6, 10, 6, 10).Width(fluidui.Px(resultContentW)).Background(fluidui.Solid(p.BgTitlebar)).NoShrink())
		maxRows := len(dt.resultRows)
		if maxRows > 200 {
			maxRows = 200
		}
		for rIdx := 0; rIdx < maxRows; rIdx++ {
			var cells []fluidui.Element
			for _, val := range dt.resultRows[rIdx] {
				cells = append(cells, fluidui.Text(val).FontSize(12).Color(p.TextPrimary).Truncate(true).Width(fluidui.Px(colW)).NoShrink())
			}
			resultEls = append(resultEls, fluidui.FlexRow(cells...).Gap(8).Padding(4, 10, 4, 10).Width(fluidui.Px(resultContentW)).NoShrink())
		}
	} else {
		resultEls = append(resultEls, fluidui.Text(dt.nui.T("db.noData")).Color(p.TextMuted).Padding(16))
	}

	resultContent := fluidui.FlexColumn(resultEls...).Gap(1)
	if resultContentW > 0 {
		resultContent = resultContent.Width(fluidui.Px(resultContentW))
	} else {
		resultContent = resultContent.Width(fluidui.Percent(100))
	}
	resultScroll := fluidui.NewScrollArea(fluidui.ScrollAreaProps{ContentWidth: resultContentW},
		resultContent,
	).ID("db-result-scroll-" + dt.tab.ID).Grow(1).Fill()

	rightPanel := fluidui.FlexColumn(editorBar, editor, resultScroll).Gap(4).Grow(1).Fill()
	return fluidui.FlexRow(leftPanel, rightPanel).ID("db-tab-" + dt.tab.ID).Grow(1).Fill().Background(fluidui.Solid(p.BgBase))
}
