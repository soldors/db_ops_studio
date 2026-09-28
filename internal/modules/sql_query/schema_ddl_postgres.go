package sql_query

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
)

// PostgreSQL 的建表脚本（§6.21.16 三期）。
//
// PG 没有 `SHOW CREATE TABLE`（§6.12.3 的 V3 写的就是"要手拼，量级同 MSSQL 那个 generator"），
// 所以这里按目录五段拼：列（含默认值/自增/注释）→ 约束 → 非约束索引 → 表注释。
//
// 两条与别家不同的取舍：
//  1. **约束里的索引不重复写**：PG 的主键/唯一约束各自带着一个索引，`pg_index` 里也有它。
//     只写"没有约束认领"的那些（`NOT EXISTS con.conindid = i.indexrelid`），否则同一张表
//     会先出一个 `CONSTRAINT ... PRIMARY KEY` 再出一个同名的 `CREATE INDEX`（§6.21.4 第 3 条）。
//  2. **自增还原成 `serial` 家族**：类型是整型、且这一列**拥有**一个序列时，写 `smallserial`/
//     `serial`/`bigserial` 并**丢掉默认值**（默认值就是 `nextval(...)`，和 serial 是同一件事的
//     两种写法）。identity 列（PG 10+）走 `GENERATED ... AS IDENTITY`，那是另一档。
//     判据是 `pg_get_serial_sequence`（服务器自己说这一列有没有关联系列），不是按名字猜。

// postgresColumnDef 是列查询的一行（纯数据，拼装与渲染分家，便于离线闸门）。
type postgresColumnDef struct {
	Name      string
	Type      string // format_type 原文，如 character varying(50)
	NotNull   bool
	Default   string // pg_get_expr 原文，空串表示没有默认值
	Identity  string // 'a' ALWAYS / 'd' BY DEFAULT / 空
	SerialSeq string // pg_get_serial_sequence 的原文，空串表示不拥有序列
	Comment   string
}

// postgresColumnDDL 把一行列定义翻成 `"名字" 类型 [修饰]` 那一段。
func postgresColumnDDL(col postgresColumnDef) string {
	parts := []string{quotePostgresIdentifier(col.Name), strings.TrimSpace(col.Type)}
	switch {
	case strings.TrimSpace(col.Identity) != "":
		// PG 10+ 的 identity：与 serial 是两种东西，各自照原样写。
		mode := "BY DEFAULT"
		if strings.TrimSpace(col.Identity) == "a" {
			mode = "ALWAYS"
		}
		parts = append(parts, "GENERATED "+mode+" AS IDENTITY")
	case serialKeywordFor(col) != "":
		// 上面的类型那一段已经被 serial 关键字取代，这里只补 NOT NULL 之类。
		parts = []string{quotePostgresIdentifier(col.Name), serialKeywordFor(col)}
	case strings.TrimSpace(col.Default) != "":
		parts = append(parts, "DEFAULT "+strings.TrimSpace(col.Default))
	}
	if col.NotNull {
		parts = append(parts, "NOT NULL")
	}
	return strings.Join(parts, " ")
}

// serialKeywordFor 判断这一列是不是 serial 家族，并交回该写的关键字（空串表示不是）。
// 只有**整型 + 拥有序列**两条同时成立才算：`int4` 的序列是 `serial`、`int8` 是 `bigserial`、
// `int2` 是 `smallserial`；其他类型即使拥有序列（少见）也照默认值原样写，不硬套关键字。
func serialKeywordFor(col postgresColumnDef) string {
	if strings.TrimSpace(col.SerialSeq) == "" || strings.TrimSpace(col.Default) == "" {
		return ""
	}
	switch strings.TrimSpace(col.Type) {
	case "smallint":
		return "smallserial"
	case "integer":
		return "serial"
	case "bigint":
		return "bigserial"
	default:
		return ""
	}
}

// assemblePostgresDDL 把五段拼成一份可以整段贴回去跑的脚本。
// 分隔符一律 `;` + 换行，最后一行也留分号（这一份是给人看/贴的，不是我们执行的那条）。
func assemblePostgresDDL(qualified string, columns []postgresColumnDef, constraints, indexes []string, tableComment string) string {
	lines := make([]string, 0, len(columns)+len(constraints)+len(indexes)+8)
	body := make([]string, 0, len(columns)+len(constraints))
	for _, col := range columns {
		body = append(body, "    "+postgresColumnDDL(col))
	}
	for _, constraint := range constraints {
		body = append(body, "    "+strings.TrimSpace(constraint))
	}
	lines = append(lines, "CREATE TABLE "+qualified+" (")
	lines = append(lines, strings.Join(body, ",\n"))
	lines = append(lines, ");")
	for _, index := range indexes {
		lines = append(lines, strings.TrimSpace(index)+";")
	}
	if comment := strings.TrimSpace(tableComment); comment != "" {
		lines = append(lines, "COMMENT ON TABLE "+qualified+" IS "+escapePostgresLiteral(comment)+";")
	}
	for _, col := range columns {
		if comment := strings.TrimSpace(col.Comment); comment != "" {
			lines = append(lines, "COMMENT ON COLUMN "+qualified+"."+quotePostgresIdentifier(col.Name)+" IS "+escapePostgresLiteral(comment)+";")
		}
	}
	return strings.Join(lines, "\n")
}

// escapePostgresLiteral 把一段注释文本变成单引号字面量。与全仓唯一那颗 escaper
// （escapeSQLString）同口径：只翻单引号——PG 的 standard_conforming_strings 默认 on，
// 反斜杠不是转义引导符，替它翻反斜杠反而会把注释改样（§6.20.13 那条口径的镜像面）。
func escapePostgresLiteral(value string) string {
	return "'" + escapeSQLString(value) + "'"
}

// generatePostgresTableDDL 是 `generateTableDDL` 的 PG 分支：连上库、五段查询、拼装。
func generatePostgresTableDDL(ctx context.Context, conn *sql.Conn, schema, object string) (string, error) {
	qualified := postgresRegClass(schema, object)
	// regclass 字面量：先把限定名按 PG 的引号规则拼好，再作为单引号字面量嵌进去。
	// 直接拼名字（不引号化）会在含大写/空格/关键字的表名上打偏（§6.12.6 那条口径的复用）。
	regclass := escapePostgresLiteral(qualified)

	columns, err := loadPostgresColumnDefs(ctx, conn, regclass)
	if err != nil {
		return "", err
	}
	if len(columns) == 0 {
		// 一张表至少一列。读不出列只有两种可能：没权限，或者对象不是表。
		return "", fmt.Errorf("读不到 %s 的列定义（表不存在或无权限）", qualified)
	}
	constraints, err := loadPostgresConstraintDefs(ctx, conn, regclass)
	if err != nil {
		return "", err
	}
	indexes, err := loadPostgresIndexDefs(ctx, conn, regclass)
	if err != nil {
		return "", err
	}
	comment, err := loadPostgresTableComment(ctx, conn, regclass)
	if err != nil {
		return "", err
	}
	return assemblePostgresDDL(qualified, columns, constraints, indexes, comment), nil
}

func loadPostgresColumnDefs(ctx context.Context, conn *sql.Conn, regclass string) ([]postgresColumnDef, error) {
	// `pg_get_serial_sequence` 接的是**表名字符串**（不是 oid），所以这里把限定名再传一次；
	// 它交回非空即表示这一列拥有那个序列（identity 列也算"拥有"）。
	query := `SELECT a.attname AS column_name,
       format_type(a.atttypid, a.atttypmod) AS column_type,
       a.attnotnull,
       COALESCE(pg_get_expr(d.adbin, d.adrelid), '') AS default_expr,
       a.attidentity,
       COALESCE(pg_get_serial_sequence(` + regclass + `, a.attname), '') AS serial_seq,
       COALESCE(col_description(a.attrelid, a.attnum), '') AS column_comment
FROM pg_attribute a
LEFT JOIN pg_attrdef d ON d.adrelid = a.attrelid AND d.adnum = a.attnum
WHERE a.attrelid = ` + regclass + `::regclass AND a.attnum > 0 AND NOT a.attisdropped
ORDER BY a.attnum`
	rows, err := conn.QueryContext(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []postgresColumnDef
	for rows.Next() {
		var col postgresColumnDef
		if err := rows.Scan(&col.Name, &col.Type, &col.NotNull, &col.Default, &col.Identity, &col.SerialSeq, &col.Comment); err != nil {
			return nil, err
		}
		out = append(out, col)
	}
	return out, rows.Err()
}

func loadPostgresConstraintDefs(ctx context.Context, conn *sql.Conn, regclass string) ([]string, error) {
	query := `SELECT conname, pg_get_constraintdef(oid)
FROM pg_constraint
WHERE conrelid = ` + regclass + `::regclass
ORDER BY CASE contype WHEN 'p' THEN 0 WHEN 'u' THEN 1 WHEN 'f' THEN 2 ELSE 3 END, conname`
	rows, err := conn.QueryContext(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var name, def string
		if err := rows.Scan(&name, &def); err != nil {
			return nil, err
		}
		out = append(out, "CONSTRAINT "+quotePostgresIdentifier(name)+" "+strings.TrimSpace(def))
	}
	return out, rows.Err()
}

func loadPostgresIndexDefs(ctx context.Context, conn *sql.Conn, regclass string) ([]string, error) {
	// 只取**没有约束认领**的索引：主键/唯一约束自己带的那个索引已经在约束段里了，
	// 再写一遍会得到两条指向同一个索引的语句（第二条还会撞名）。
	query := `SELECT pg_get_indexdef(i.indexrelid)
FROM pg_index i
WHERE i.indrelid = ` + regclass + `::regclass
  AND NOT EXISTS (SELECT 1 FROM pg_constraint con WHERE con.conindid = i.indexrelid)
ORDER BY i.indexrelid`
	rows, err := conn.QueryContext(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var def string
		if err := rows.Scan(&def); err != nil {
			return nil, err
		}
		out = append(out, strings.TrimSpace(def))
	}
	return out, rows.Err()
}

func loadPostgresTableComment(ctx context.Context, conn *sql.Conn, regclass string) (string, error) {
	var comment string
	if err := conn.QueryRowContext(ctx,
		`SELECT COALESCE(obj_description(`+regclass+`::regclass, 'pg_class'), '')`).Scan(&comment); err != nil {
		if err == sql.ErrNoRows {
			return "", nil
		}
		return "", err
	}
	return comment, nil
}
