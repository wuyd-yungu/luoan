// protodoc 从 api/proto 下的 .proto 文件生成业务协议表（docs/PROTOCOL.md + docs/protocol.csv）。
//
// 用法：go run ./cmd/protodoc  或  make proto-doc
// 只解析我们约定的 proto 子集（enum 协议号 + message 结构体 + 行尾 // 注释），
// 不依赖第三方 protoc 插件，格式规范变化时在此处同步。
package main

import (
	"encoding/csv"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// ============ proto 解析（约定子集） ============

type enumVal struct {
	Name    string
	Num     int
	Comment string
}

type enumInfo struct {
	Name   string
	Values []enumVal
}

type fieldInfo struct {
	Num     int
	Type    string
	Name    string
	Comment string
}

type msgInfo struct {
	Name   string
	Fields []fieldInfo
}

type protoInfo struct {
	File     string
	Pkg      string
	Enums    []enumInfo
	Messages []msgInfo
}

var (
	rePackage = regexp.MustCompile(`^\s*package\s+([\w.]+)\s*;`)
	reEnum    = regexp.MustCompile(`^\s*enum\s+(\w+)\s*\{`)
	reMsg     = regexp.MustCompile(`^\s*message\s+(\w+)\s*\{`)
	reField   = regexp.MustCompile(`^\s*(repeated\s+)?([\w.]+)\s+(\w+)\s*=\s*(\d+)`)
	reComment = regexp.MustCompile(`//\s*(.*)$`)
)

func stripComment(line string) string {
	if i := strings.Index(line, "//"); i >= 0 {
		return strings.TrimSpace(line[:i])
	}
	return strings.TrimSpace(line)
}

func parseProto(path string) (*protoInfo, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	pi := &protoInfo{File: filepath.ToSlash(path)}
	lines := strings.Split(string(data), "\n")

	var curEnum *enumInfo
	var curMsg *msgInfo
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if curEnum != nil {
			if strings.HasPrefix(trimmed, "}") {
				pi.Enums = append(pi.Enums, *curEnum)
				curEnum = nil
				continue
			}
			// 枚举值：NAME = N; // comment
			comment := ""
			if m := reComment.FindStringSubmatch(line); m != nil {
				comment = strings.TrimSpace(m[1])
			}
			body := stripComment(line)
			parts := strings.FieldsFunc(body, func(r rune) bool { return r == '=' || r == ';' || r == ' ' || r == '\t' })
			if len(parts) >= 2 {
				num := 0
				fmt.Sscanf(parts[len(parts)-1], "%d", &num)
				curEnum.Values = append(curEnum.Values, enumVal{Name: parts[0], Num: num, Comment: comment})
			}
			continue
		}
		if curMsg != nil {
			if strings.HasPrefix(trimmed, "}") {
				pi.Messages = append(pi.Messages, *curMsg)
				curMsg = nil
				continue
			}
			if m := reField.FindStringSubmatch(line); m != nil {
				comment := ""
				if c := reComment.FindStringSubmatch(line); c != nil {
					comment = strings.TrimSpace(c[1])
				}
				typ := m[2]
				if m[1] != "" {
					typ = "repeated " + typ
				}
				num := 0
				fmt.Sscanf(m[4], "%d", &num)
				curMsg.Fields = append(curMsg.Fields, fieldInfo{Num: num, Type: typ, Name: m[3], Comment: comment})
			}
			continue
		}
		if m := rePackage.FindStringSubmatch(line); m != nil {
			pi.Pkg = m[1]
			continue
		}
		if m := reEnum.FindStringSubmatch(line); m != nil {
			e := enumInfo{Name: m[1]}
			curEnum = &e
			continue
		}
		if m := reMsg.FindStringSubmatch(line); m != nil {
			mi := msgInfo{Name: m[1]}
			curMsg = &mi
			// 单行空消息 message Xxx {}：立即结束
			body := stripComment(line)
			if strings.HasSuffix(body, "}") {
				pi.Messages = append(pi.Messages, *curMsg)
				curMsg = nil
			}
			continue
		}
	}
	if curEnum != nil {
		pi.Enums = append(pi.Enums, *curEnum)
	}
	if curMsg != nil {
		pi.Messages = append(pi.Messages, *curMsg)
	}
	return pi, nil
}

// ============ 输出 ============

// directionOf 按消息命名约定判定方向：
// Req=客户端请求；Resp=服务端响应；含 Push/Notify/Event=服务端主动推送；其余=框架帧
func directionOf(name string) string {
	switch {
	case strings.HasSuffix(name, "Req"):
		return "Req"
	case strings.HasSuffix(name, "Resp"):
		return "Resp"
	case strings.Contains(name, "Push"), strings.HasSuffix(name, "Notify"), strings.HasSuffix(name, "Event"):
		return "Notify"
	default:
		return "Frame"
	}
}

// dirRank 方向分组排序：Req -> Resp -> Notify -> Frame
func dirRank(d string) int {
	switch d {
	case "Req":
		return 0
	case "Resp":
		return 1
	case "Notify":
		return 2
	default:
		return 3
	}
}

func sortMessagesByDir(msgs []msgInfo) {
	sort.SliceStable(msgs, func(i, j int) bool {
		return dirRank(directionOf(msgs[i].Name)) < dirRank(directionOf(msgs[j].Name))
	})
}

func enumTable(e enumInfo) string {
	var b strings.Builder
	fmt.Fprintf(&b, "| %s | 值 | 说明 |\n| --- | --- | --- |\n", e.Name)
	for _, v := range e.Values {
		fmt.Fprintf(&b, "| %s | %d | %s |\n", v.Name, v.Num, v.Comment)
	}
	return b.String()
}

func msgTables(msgs []msgInfo) string {
	sortMessagesByDir(msgs) // Req -> Resp -> Notify -> Frame
	var b strings.Builder
	for _, m := range msgs {
		fmt.Fprintf(&b, "**%s**（%s）\n\n", m.Name, directionOf(m.Name))
		if len(m.Fields) == 0 {
			b.WriteString("（无字段）\n\n")
			continue
		}
		b.WriteString("| 字段 | 类型 | 说明 |\n| --- | --- | --- |\n")
		for _, f := range m.Fields {
			fmt.Fprintf(&b, "| %s | `%s` | %s |\n", f.Name, f.Type, f.Comment)
		}
		b.WriteString("\n")
	}
	return b.String()
}

func renderMD(protos []*protoInfo) string {
	var b strings.Builder
	b.WriteString("# 业务协议表\n\n")
	b.WriteString("> 自动生成，勿手改。源文件：`api/proto/**/*.proto`；重新生成：`make proto-doc`。\n")
	b.WriteString("> 客户端配合：用同版本 proto 生成代码后，按下表协议号（帧头 `cmd`）与结构体（body）收发。\n\n")

	for _, p := range protos {
		fmt.Fprintf(&b, "## %s（%s）\n\n", p.Pkg, p.File)
		for _, e := range p.Enums {
			if len(e.Values) == 0 {
				continue
			}
			if e.Name == "Cmd" {
				b.WriteString("### 协议号（帧头 cmd）\n\n")
			} else {
				fmt.Fprintf(&b, "### 枚举 %s\n\n", e.Name)
			}
			b.WriteString(enumTable(e))
			b.WriteString("\n")
		}
		if len(p.Messages) > 0 {
			b.WriteString("### 消息结构（body 内容）\n\n")
			b.WriteString(msgTables(p.Messages))
		}
	}
	return b.String()
}

func renderCSV(protos []*protoInfo) string {
	var b strings.Builder
	w := csv.NewWriter(&b)
	_ = w.Write([]string{"服务", "类型", "协议号/名称", "方向", "字段", "类型", "说明"})
	for _, p := range protos {
		for _, e := range p.Enums {
			for _, v := range e.Values {
				_ = w.Write([]string{p.Pkg, "cmd/" + e.Name, fmt.Sprintf("%s=%d", v.Name, v.Num), "", "", "", v.Comment})
			}
		}
		msgs := append([]msgInfo(nil), p.Messages...)
		sortMessagesByDir(msgs)
		for _, m := range msgs {
			for _, f := range m.Fields {
				_ = w.Write([]string{p.Pkg, "msg/" + m.Name, f.Name, directionOf(m.Name), f.Type, "", f.Comment})
			}
		}
	}
	w.Flush()
	return b.String()
}

func main() {
	// 递归扫描 api/proto 下全部 proto（新增服务无需改本工具）
	var matches []string
	err := filepath.WalkDir("api/proto", func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() && strings.HasSuffix(path, ".proto") {
			matches = append(matches, path)
		}
		return nil
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "walk proto failed: %v\n", err)
		os.Exit(1)
	}
	sort.Strings(matches)

	var protos []*protoInfo
	for _, r := range matches {
		pi, err := parseProto(r)
		if err != nil {
			fmt.Fprintf(os.Stderr, "parse %s failed: %v\n", r, err)
			os.Exit(1)
		}
		protos = append(protos, pi)
	}
	sort.Slice(protos, func(i, j int) bool { return protos[i].File < protos[j].File })

	if err := os.MkdirAll("docs", 0o755); err != nil {
		fmt.Fprintf(os.Stderr, "mkdir docs failed: %v\n", err)
		os.Exit(1)
	}
	if err := os.WriteFile("docs/PROTOCOL.md", []byte(renderMD(protos)), 0o644); err != nil {
		fmt.Fprintf(os.Stderr, "write PROTOCOL.md failed: %v\n", err)
		os.Exit(1)
	}
	// CSV 加 UTF-8 BOM，Excel 直接打开不乱码
	csvData := append([]byte{0xEF, 0xBB, 0xBF}, []byte(renderCSV(protos))...)
	if err := os.WriteFile("docs/protocol.csv", csvData, 0o644); err != nil {
		fmt.Fprintf(os.Stderr, "write protocol.csv failed: %v\n", err)
		os.Exit(1)
	}
	fmt.Println("OK: docs/PROTOCOL.md, docs/protocol.csv generated")
}
