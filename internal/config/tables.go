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
	register(m, CfgAvatar{}, buildAvatar, seedAvatarCSV)
	register(m, CfgFrame{}, buildFrame, seedFrameCSV)
	register(m, CfgSkin{}, buildSkin, seedSkinCSV)
}

// ============ 行类型（bson tag = CSV 列名 = 库内字段名） ============

// ItemRow 道具定义行
type ItemRow struct {
	ID    int64  `bson:"id"`
	Name  string `bson:"name"`
	Stack int32  `bson:"stack"`

	// 外观道具配置：使用该道具解锁对应外观资源
	//   AppearanceType: 0=普通道具，1=头像，2=头像框，3=形象（见 appearance.Kind）
	//   AppearanceID:   解锁的资源 ID（avatar/frame/skin 表）
	//   DurationSec:    有效期秒数（0=永久）
	AppearanceType int32 `bson:"appearance_type"`
	AppearanceID   int64 `bson:"appearance_id"`
	DurationSec    int64 `bson:"duration_sec"`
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

// AvatarRow 头像定义行
type AvatarRow struct {
	ID   int64  `bson:"id"`
	Name string `bson:"name"`
}

// FrameRow 头像框定义行
type FrameRow struct {
	ID   int64  `bson:"id"`
	Name string `bson:"name"`
}

// SkinRow 形象定义行
type SkinRow struct {
	ID   int64  `bson:"id"`
	Name string `bson:"name"`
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

// CfgAvatar 头像表：ID -> 头像定义（登录时外观模块据此加载拥有列表与默认穿戴）
type CfgAvatar struct {
	Avatars map[int64]AvatarRow
}

func (CfgAvatar) TableName() string { return "avatar" }

// Avatar 按 ID 取头像定义
func (c CfgAvatar) Avatar(id int64) (AvatarRow, bool) {
	v, ok := c.Avatars[id]
	return v, ok
}

// CfgFrame 头像框表：ID -> 头像框定义
type CfgFrame struct {
	Frames map[int64]FrameRow
}

func (CfgFrame) TableName() string { return "frame" }

// Frame 按 ID 取头像框定义
func (c CfgFrame) Frame(id int64) (FrameRow, bool) {
	v, ok := c.Frames[id]
	return v, ok
}

// CfgSkin 形象表：ID -> 形象定义
type CfgSkin struct {
	Skins map[int64]SkinRow
}

func (CfgSkin) TableName() string { return "skin" }

// Skin 按 ID 取形象定义
func (c CfgSkin) Skin(id int64) (SkinRow, bool) {
	v, ok := c.Skins[id]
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

func buildAvatar(rows []bson.M) (any, error) {
	rs, err := buildRows(rows, []AvatarRow{})
	if err != nil {
		return nil, err
	}
	t := CfgAvatar{Avatars: make(map[int64]AvatarRow, len(rs))}
	for _, r := range rs {
		t.Avatars[r.ID] = r
	}
	return t, nil
}

func buildFrame(rows []bson.M) (any, error) {
	rs, err := buildRows(rows, []FrameRow{})
	if err != nil {
		return nil, err
	}
	t := CfgFrame{Frames: make(map[int64]FrameRow, len(rs))}
	for _, r := range rs {
		t.Frames[r.ID] = r
	}
	return t, nil
}

func buildSkin(rows []bson.M) (any, error) {
	rs, err := buildRows(rows, []SkinRow{})
	if err != nil {
		return nil, err
	}
	t := CfgSkin{Skins: make(map[int64]SkinRow, len(rs))}
	for _, r := range rs {
		t.Skins[r.ID] = r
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
		// 外观道具列（appearance_type,appearance_id,duration_sec）可缺省，缺省为普通道具
		var appType, appID, duration int64
		if len(row) >= 6 {
			if appType, err = parseCSVInt(row, 3); err != nil {
				return nil, fmt.Errorf("item.csv row %d: bad appearance_type: %w", i+1, err)
			}
			if appID, err = parseCSVInt(row, 4); err != nil {
				return nil, fmt.Errorf("item.csv row %d: bad appearance_id: %w", i+1, err)
			}
			if duration, err = parseCSVInt(row, 5); err != nil {
				return nil, fmt.Errorf("item.csv row %d: bad duration_sec: %w", i+1, err)
			}
		}
		m, err := marshalToBSON(ItemRow{
			ID: id, Name: strings.TrimSpace(row[1]), Stack: int32(stack),
			AppearanceType: int32(appType), AppearanceID: appID, DurationSec: duration,
		})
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

// seedAvatarCSV 头像表 CSV（列：id,name）
func seedAvatarCSV(path string) ([]bson.M, error) {
	return seedNameIDCSV(path, "avatar", func(id int64, name string) (bson.M, error) {
		return marshalToBSON(AvatarRow{ID: id, Name: name})
	})
}

// seedFrameCSV 头像框表 CSV（列：id,name）
func seedFrameCSV(path string) ([]bson.M, error) {
	return seedNameIDCSV(path, "frame", func(id int64, name string) (bson.M, error) {
		return marshalToBSON(FrameRow{ID: id, Name: name})
	})
}

// seedSkinCSV 形象表 CSV（列：id,name）
func seedSkinCSV(path string) ([]bson.M, error) {
	return seedNameIDCSV(path, "skin", func(id int64, name string) (bson.M, error) {
		return marshalToBSON(SkinRow{ID: id, Name: name})
	})
}

// seedNameIDCSV 通用两列（id,name）表播种
func seedNameIDCSV(path, table string, row func(id int64, name string) (bson.M, error)) ([]bson.M, error) {
	rows, err := readCSV(path)
	if err != nil {
		return nil, err
	}
	var out []bson.M
	for i, line := range rows {
		if i == 0 || len(line) < 2 {
			continue
		}
		id, err := parseCSVInt(line, 0)
		if err != nil {
			return nil, fmt.Errorf("%s.csv row %d: bad id: %w", table, i+1, err)
		}
		m, err := row(id, strings.TrimSpace(line[1]))
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, nil
}
