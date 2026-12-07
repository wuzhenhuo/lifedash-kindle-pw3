package main

import "strings"

// Todo 一条待办。json 标签同时给手机编辑网页的接口用。
type Todo struct {
	Text string `json:"text"`
	Done bool   `json:"done"`
}

// parseTodos 解析 todos.txt。一行一条，`[ ]` 未完成，`[x]`/`[X]`/`☑` 已完成，
// 行首的 `-`、`*` 等项目符号会被忽略，`#` 开头是注释。
func parseTodos(data string) []Todo {
	var out []Todo
	for _, raw := range strings.Split(strings.ReplaceAll(data, "\r\n", "\n"), "\n") {
		line := strings.TrimSpace(strings.TrimPrefix(raw, "\ufeff"))
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		line = strings.TrimSpace(strings.TrimLeft(line, "-*•·>"))
		done := false
		upper := strings.ToUpper(line)
		switch {
		case strings.HasPrefix(line, "[ ]"):
			line = line[3:]
		case strings.HasPrefix(upper, "[X]"), strings.HasPrefix(upper, "[√]"):
			done = true
			line = line[3:]
		case strings.HasPrefix(line, "□"):
			line = line[len("□"):]
		case strings.HasPrefix(line, "☑"), strings.HasPrefix(line, "■"):
			done = true
			line = line[len("☑"):]
		}
		text := strings.TrimSpace(line)
		if text == "" {
			continue
		}
		out = append(out, Todo{Text: text, Done: done})
	}
	return out
}

// formatTodos 写回规范格式，方便用户在电脑上继续编辑。
func formatTodos(ts []Todo) string {
	var b strings.Builder
	b.WriteString("# 明日看板待办：一行一条，[ ] 未完成，[x] 已完成。保存为 UTF-8 即可生效。\n")
	for _, t := range ts {
		if t.Done {
			b.WriteString("- [x] ")
		} else {
			b.WriteString("- [ ] ")
		}
		b.WriteString(t.Text)
		b.WriteByte('\n')
	}
	return b.String()
}
