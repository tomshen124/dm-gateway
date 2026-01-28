package api

import (
	"regexp"
	"strings"
)

type SQLMeta struct {
	Op     string
	Tables []string
	Cols   []string // for INSERT column list when available
}

var (
	reSelect      = regexp.MustCompile(`(?is)^\s*SELECT\b.*?\bFROM\s+([` + "`\"" + `\[]?[A-Za-z0-9_\.]+[` + "`\"" + `\]]?)`)
	reWithSelect  = regexp.MustCompile(`(?is)^\s*WITH\b.*?\bSELECT\b.*?\bFROM\s+([` + "`\"" + `\[]?[A-Za-z0-9_\.]+[` + "`\"" + `\]]?)`)
	reInsert      = regexp.MustCompile(`(?is)^\s*INSERT\s+INTO\s+([` + "`\"" + `\[]?[A-Za-z0-9_\.]+[` + "`\"" + `\]]?)\s*(\(([^)]*)\))?`)
	reUpdate      = regexp.MustCompile(`(?is)^\s*UPDATE\s+([` + "`\"" + `\[]?[A-Za-z0-9_\.]+[` + "`\"" + `\]]?)\s+SET\b`)
	reDelete      = regexp.MustCompile(`(?is)^\s*DELETE\s+FROM\s+([` + "`\"" + `\[]?[A-Za-z0-9_\.]+[` + "`\"" + `\]]?)`)
	reCreate      = regexp.MustCompile(`(?is)^\s*CREATE\s+TABLE\s+([` + "`\"" + `\[]?[A-Za-z0-9_\.]+[` + "`\"" + `\]]?)`)
	reAlter       = regexp.MustCompile(`(?is)^\s*ALTER\s+TABLE\s+([` + "`\"" + `\[]?[A-Za-z0-9_\.]+[` + "`\"" + `\]]?)`)
	reDrop        = regexp.MustCompile(`(?is)^\s*DROP\s+TABLE\s+([` + "`\"" + `\[]?[A-Za-z0-9_\.]+[` + "`\"" + `\]]?)`)
	reMerge       = regexp.MustCompile(`(?is)^\s*MERGE\s+INTO\s+([` + "`\"" + `\[]?[A-Za-z0-9_\.]+[` + "`\"" + `\]]?)`)
	reTruncate    = regexp.MustCompile(`(?is)^\s*TRUNCATE\s+TABLE\s+([` + "`\"" + `\[]?[A-Za-z0-9_\.]+[` + "`\"" + `\]]?)`)
	reCreateIndex = regexp.MustCompile(`(?is)^\s*CREATE\s+(?:UNIQUE\s+)?INDEX\s+\S+\s+ON\s+([` + "`\"" + `\[]?[A-Za-z0-9_\.]+[` + "`\"" + `\]]?)`)
)

func ExtractSQLMeta(sql string) SQLMeta {
	s := normalizeSQL(sql)
	// normalize spaces for simple regex matching
	// Try in order of common operations
	if m := reSelect.FindStringSubmatch(s); len(m) > 1 {
		return SQLMeta{Op: "SELECT", Tables: []string{cleanIdent(m[1])}}
	}
	if m := reWithSelect.FindStringSubmatch(s); len(m) > 1 {
		return SQLMeta{Op: "SELECT", Tables: []string{cleanIdent(m[1])}}
	}
	if m := reInsert.FindStringSubmatch(s); len(m) > 1 {
		cols := []string{}
		if len(m) >= 4 && strings.TrimSpace(m[3]) != "" {
			for _, c := range strings.Split(m[3], ",") {
				cols = append(cols, cleanIdent(c))
			}
		}
		return SQLMeta{Op: "INSERT", Tables: []string{cleanIdent(m[1])}, Cols: cols}
	}
	if m := reUpdate.FindStringSubmatch(s); len(m) > 1 {
		return SQLMeta{Op: "UPDATE", Tables: []string{cleanIdent(m[1])}}
	}
	if m := reDelete.FindStringSubmatch(s); len(m) > 1 {
		return SQLMeta{Op: "DELETE", Tables: []string{cleanIdent(m[1])}}
	}
	if m := reMerge.FindStringSubmatch(s); len(m) > 1 {
		return SQLMeta{Op: "MERGE", Tables: []string{cleanIdent(m[1])}}
	}
	if m := reTruncate.FindStringSubmatch(s); len(m) > 1 {
		return SQLMeta{Op: "TRUNCATE", Tables: []string{cleanIdent(m[1])}}
	}
	if m := reCreate.FindStringSubmatch(s); len(m) > 1 {
		return SQLMeta{Op: "CREATE_TABLE", Tables: []string{cleanIdent(m[1])}}
	}
	if m := reCreateIndex.FindStringSubmatch(s); len(m) > 1 {
		return SQLMeta{Op: "CREATE_INDEX", Tables: []string{cleanIdent(m[1])}}
	}
	if m := reAlter.FindStringSubmatch(s); len(m) > 1 {
		return SQLMeta{Op: "ALTER_TABLE", Tables: []string{cleanIdent(m[1])}}
	}
	if m := reDrop.FindStringSubmatch(s); len(m) > 1 {
		return SQLMeta{Op: "DROP_TABLE", Tables: []string{cleanIdent(m[1])}}
	}
	return SQLMeta{}
}

func cleanIdent(s string) string {
	t := strings.TrimSpace(s)
	t = strings.Trim(t, "`\"")
	t = strings.Trim(t, "[]")
	return t
}

func normalizeSQL(sql string) string {
	stripped := stripLeadingSQLComments(sql)
	return strings.TrimSpace(stripped)
}

func containsKeyword(s string, keyword string) bool {
	upper := strings.ToUpper(s)
	kw := strings.ToUpper(keyword)
	idx := strings.Index(upper, kw)
	for idx != -1 {
		beforeOK := idx == 0 || !isAlphaNumeric(upper[idx-1])
		afterIdx := idx + len(kw)
		afterOK := afterIdx >= len(upper) || !isAlphaNumeric(upper[afterIdx])
		if beforeOK && afterOK {
			return true
		}
		nextStart := idx + 1
		if nextStart >= len(upper) {
			break
		}
		nextIdx := strings.Index(upper[nextStart:], kw)
		if nextIdx == -1 {
			break
		}
		idx = nextStart + nextIdx
	}
	return false
}

func stripLeadingSQLComments(sql string) string {
	s := sql
	for {
		s = strings.TrimLeft(s, " \t\r\n")
		switch {
		case strings.HasPrefix(s, "--"):
			if idx := strings.IndexByte(s, '\n'); idx >= 0 {
				s = s[idx+1:]
				continue
			}
			return ""
		case strings.HasPrefix(s, "/*"):
			if end := strings.Index(s, "*/"); end >= 0 {
				s = s[end+2:]
				continue
			}
			return ""
		default:
			return s
		}
	}
}

func isAlphaNumeric(b byte) bool {
	return (b >= 'A' && b <= 'Z') || (b >= 'a' && b <= 'z') || (b >= '0' && b <= '9') || b == '_'
}
