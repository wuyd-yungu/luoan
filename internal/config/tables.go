package config

import (
	"encoding/csv"
	"fmt"
	"os"
	"strconv"
	"strings"

	"go.mongodb.org/mongo-driver/bson"
)

// registerTables 注册项目全部配置表。
// 新增一张表：定义 CfgXxx 表类型 + XxxRow 行类型（bson tag 与 CSV 列名一致），
// 然后在此 register(CfgXxx{}, buildXxx, seedXxxCSV) 一行。
func registerTables(m *Manager) {
	register(m, CfgItem{}, buildItem, seedItemCSV)
	register(m, CfgBag{}, buildBag, seedBagCSV)
	register(m, CfgTask{}, buildTask, seedTaskCSV)
	register(m, CfgLevelAttr{}, buildLevelAttr, seedLevelAttrCSV)
}

// ============ 行类型（bson tag = CSV 列名 = 库内字段名） ============

// ItemRow 道具定义行
type ItemRow struct {
	ID    int64  `bson:"id"`
	Name  string `bson:"name"`
	Stack int32  `bson:"stack"`
}

// BagRow 初始背包行
type BagRow struct {
	ItemID int64 `bson:"item_id"`
	Count  int32 `bson:"count"`
}

// TaskRow 任务定义行
type TaskRow struct {
	ID           int64  `bson:"id"`
	Name         string `bson:"name"`
	TargetType   int32  `bson:"target_type"`
	Target       int32  `bson:"target"`
	RewardItemID int64  `bson:"reward_item_id"`
	RewardCount  int32  `bson:"reward_count"`
}

// LevelAttrRow 等级属性行
type LevelAttrRow struct {
	Level   int32 `bson:"level"`
	ExpNeed int32 `bson:"exp_need"`
	Attack  int32 `bson:"attack"`
	Defense int32 `bson:"defense"`
}

// ============ 表类型（TableName 即集合名） ============

// CfgItem 道具表：ID -> 道具定义
type CfgItem struct {
	Items map[int64]ItemRow
}

func (CfgItem) TableName() string { return "item" }

// Item 按 ID 取道具定义
func (c CfgItem) Item(id int64) (ItemRow, bool) {
	v, ok := c.Items[id]
	return v, ok
}

// CfgBag 初始背包表：登录时 BagService 据此加载初始道具
type CfgBag struct {
	Rows []BagRow
}

func (CfgBag) TableName() string { return "init_bag" }

// CfgTask 任务表：ID -> 任务定义
type CfgTask struct {
	Tasks map[int64]TaskRow
}

func (CfgTask) TableName() string { return "task" }

// Task 按 ID 取任务定义
func (c CfgTask) Task(id int64) (TaskRow, bool) {
	v, ok := c.Tasks[id]
	return v, ok
}

// CfgLevelAttr 等级属性表：level -> 属性
type CfgLevelAttr struct {
	Attrs map[int32]LevelAttrRow
}

func (CfgLevelAttr) TableName() string { return "level_attr" }

// Attr 按等级取属性
func (c CfgLevelAttr) Attr(level int32) (LevelAttrRow, bool) {
	v, ok := c.Attrs[level]
	return v, ok
}

// ============ 构建：bson 行 -> 内存表 ============

func buildRows[T any](rows []bson.M, out []T) ([]T, error) {
	for _, r := range rows {
		var row T
		b, err := bson.Marshal(r)
		if err != nil {
			return nil, err
		}
		if err := bson.Unmarshal(b, &row); err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return out, nil
}

func buildItem(rows []bson.M) (any, error) {
	rs, err := buildRows(rows, []ItemRow{})
	if err != nil {
		return nil, err
	}
	t := CfgItem{Items: make(map[int64]ItemRow, len(rs))}
	for _, r := range rs {
		t.Items[r.ID] = r
	}
	return t, nil
}

func buildBag(rows []bson.M) (any, error) {
	rs, err := buildRows(rows, []BagRow{})
	if err != nil {
		return nil, err
	}
	return CfgBag{Rows: rs}, nil
}

func buildTask(rows []bson.M) (any, error) {
	rs, err := buildRows(rows, []TaskRow{})
	if err != nil {
		return nil, err
	}
	t := CfgTask{Tasks: make(map[int64]TaskRow, len(rs))}
	for _, r := range rs {
		t.Tasks[r.ID] = r
	}
	return t, nil
}

func buildLevelAttr(rows []bson.M) (any, error) {
	rs, err := buildRows(rows, []LevelAttrRow{})
	if err != nil {
		return nil, err
	}
	t := CfgLevelAttr{Attrs: make(map[int32]LevelAttrRow, len(rs))}
	for _, r := range rs {
		t.Attrs[r.Level] = r
	}
	return t, nil
}

// ============ CSV 播种：CSV -> bson 行（首次启动导入 luoan-config） ============

func readCSV(path string) ([][]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	r := csv.NewReader(f)
	r.FieldsPerRecord = -1
	return r.ReadAll()
}

// marshalToBSON 行结构体 -> bson.M（与库内文档同构）
func marshalToBSON(row any) (bson.M, error) {
	b, err := bson.Marshal(row)
	if err != nil {
		return nil, err
	}
	var m bson.M
	if err := bson.Unmarshal(b, &m); err != nil {
		return nil, err
	}
	return m, nil
}

func parseCSVInt(row []string, col int) (int64, error) {
	return strconv.ParseInt(strings.TrimSpace(row[col]), 10, 64)
}

func seedItemCSV(path string) ([]bson.M, error) {
	rows, err := readCSV(path)
	if err != nil {
		return nil, err
	}
	var out []bson.M
	for i, row := range rows {
		if i == 0 || len(row) < 3 {
			continue
		}
		id, err := parseCSVInt(row, 0)
		if err != nil {
			return nil, fmt.Errorf("item.csv row %d: bad id: %w", i+1, err)
		}
		stack, err := parseCSVInt(row, 2)
		if err != nil {
			return nil, fmt.Errorf("item.csv row %d: bad stack: %w", i+1, err)
		}
		m, err := marshalToBSON(ItemRow{ID: id, Name: strings.TrimSpace(row[1]), Stack: int32(stack)})
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, nil
}

func seedBagCSV(path string) ([]bson.M, error) {
	rows, err := readCSV(path)
	if err != nil {
		return nil, err
	}
	var out []bson.M
	for i, row := range rows {
		if i == 0 || len(row) < 2 {
			continue
		}
		itemID, err := parseCSVInt(row, 0)
		if err != nil {
			return nil, fmt.Errorf("init_bag.csv row %d: bad item_id: %w", i+1, err)
		}
		count, err := parseCSVInt(row, 1)
		if err != nil {
			return nil, fmt.Errorf("init_bag.csv row %d: bad count: %w", i+1, err)
		}
		m, err := marshalToBSON(BagRow{ItemID: itemID, Count: int32(count)})
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, nil
}

func seedTaskCSV(path string) ([]bson.M, error) {
	rows, err := readCSV(path)
	if err != nil {
		return nil, err
	}
	var out []bson.M
	for i, row := range rows {
		if i == 0 || len(row) < 6 {
			continue
		}
		id, err := parseCSVInt(row, 0)
		if err != nil {
			return nil, fmt.Errorf("task.csv row %d: bad id: %w", i+1, err)
		}
		targetType, err := parseCSVInt(row, 2)
		if err != nil {
			return nil, fmt.Errorf("task.csv row %d: bad target_type: %w", i+1, err)
		}
		target, err := parseCSVInt(row, 3)
		if err != nil {
			return nil, fmt.Errorf("task.csv row %d: bad target: %w", i+1, err)
		}
		rewardItem, err := parseCSVInt(row, 4)
		if err != nil {
			return nil, fmt.Errorf("task.csv row %d: bad reward_item_id: %w", i+1, err)
		}
		rewardCount, err := parseCSVInt(row, 5)
		if err != nil {
			return nil, fmt.Errorf("task.csv row %d: bad reward_count: %w", i+1, err)
		}
		m, err := marshalToBSON(TaskRow{
			ID: id, Name: strings.TrimSpace(row[1]),
			TargetType: int32(targetType), Target: int32(target),
			RewardItemID: rewardItem, RewardCount: int32(rewardCount),
		})
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, nil
}

func seedLevelAttrCSV(path string) ([]bson.M, error) {
	rows, err := readCSV(path)
	if err != nil {
		return nil, err
	}
	var out []bson.M
	for i, row := range rows {
		if i == 0 || len(row) < 4 {
			continue
		}
		nums := make([]int64, 4)
		for j, col := range []int{0, 1, 2, 3} {
			n, err := parseCSVInt(row, col)
			if err != nil {
				return nil, fmt.Errorf("level_attr.csv row %d: bad col%d: %w", i+1, col, err)
			}
			nums[j] = n
		}
		m, err := marshalToBSON(LevelAttrRow{
			Level: int32(nums[0]), ExpNeed: int32(nums[1]),
			Attack: int32(nums[2]), Defense: int32(nums[3]),
		})
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, nil
}
