// Package config 策划配置表全局管理器。
//
// 设计：
//   - 配置表是所有玩家共用的静态数据，服务器启动时从 MongoDB 的 luoan-config 库
//     一次性加载进内存，任何代码通过全局单例 config.Configs 类型化读取：
//     tab, ok := config.Configs.Of[config.CfgTask]()
//   - 支持热刷新：GM 侧触发 config.Configs.Reload(ctx, "task", ...) 后，
//     对应表从 luoan-config 库重新加载并原子替换（旧表引用仍安全），
//     Reload(ctx) 不带表名则全量刷新；Version(name) 可查刷新次数。
//   - 首次启动播种：集合为空时从 configs/tables/*.csv 导入 luoan-config，
//     之后以库内数据为准（策划可直接在库内改，GM 刷新即生效）。
package config

import (
	"context"
	"fmt"
	"path/filepath"
	"sync"

	"go.mongodb.org/mongo-driver/bson"
)

// Table 配置表类型标记：表结构体实现 TableName 即注册为一张表
type Table interface {
	TableName() string
}

// tableDef 一张表的构建定义：bson 行 -> 内存表；CSV -> bson 行（播种）
type tableDef struct {
	build   func(rows []bson.M) (any, error)
	csvSeed func(path string) ([]bson.M, error)
}

// Manager 配置表管理器（全局单例，见 Configs）
type Manager struct {
	mu      sync.RWMutex
	store   RowStore
	csvDir  string
	defs    map[string]tableDef
	tables  map[string]any
	version map[string]int64
}

// New 创建管理器；store 为行存储（MongoStore），csvDir 为播种 CSV 目录
func New(store RowStore, csvDir string) *Manager {
	return &Manager{
		store:   store,
		csvDir:  csvDir,
		defs:    make(map[string]tableDef),
		tables:  make(map[string]any),
		version: make(map[string]int64),
	}
}

// Configs 全局配置表单例：InitConfigs 初始化后，任何代码可 Configs.Of[T]() 读取
var Configs *Manager

// InitConfigs 创建并初始化全局单例；一般由 logic 服务 Configure 阶段调用一次
func InitConfigs(store RowStore, csvDir string) *Manager {
	Configs = New(store, csvDir)
	registerTables(Configs)
	return Configs
}

// register 注册一张表：zero 表类型（提供 TableName）+ 构建 + CSV 播种
func register[T Table](m *Manager, zero T, build func([]bson.M) (any, error), seed func(string) ([]bson.M, error)) {
	m.defs[zero.TableName()] = tableDef{build: build, csvSeed: seed}
}

// Init 启动初始化：空集合先播种 CSV，再从库加载全部表到内存
func (m *Manager) Init(ctx context.Context) error {
	for name, def := range m.defs {
		n, err := m.store.Count(ctx, name)
		if err != nil {
			return fmt.Errorf("config: count %s: %w", name, err)
		}
		if n == 0 {
			rows, err := def.csvSeed(filepath.Join(m.csvDir, name+".csv"))
			if err != nil {
				return fmt.Errorf("config: seed %s from csv: %w", name, err)
			}
			if err := m.store.Replace(ctx, name, rows); err != nil {
				return fmt.Errorf("config: seed %s to db: %w", name, err)
			}
		}
	}
	return m.ReloadAll(ctx)
}

// ReloadAll 全量刷新：从库重新加载全部表并原子替换
func (m *Manager) ReloadAll(ctx context.Context) error {
	for name := range m.defs {
		if err := m.reloadOne(ctx, name); err != nil {
			return err
		}
	}
	return nil
}

// Reload 刷新指定表（GM 入口）：不带表名等价全量刷新
func (m *Manager) Reload(ctx context.Context, names ...string) error {
	if len(names) == 0 {
		return m.ReloadAll(ctx)
	}
	for _, name := range names {
		if _, ok := m.defs[name]; !ok {
			return fmt.Errorf("config: unknown table %q", name)
		}
		if err := m.reloadOne(ctx, name); err != nil {
			return err
		}
	}
	return nil
}

// reloadOne 单表重载：读库 -> 构建 -> 原子替换
func (m *Manager) reloadOne(ctx context.Context, name string) error {
	def, ok := m.defs[name]
	if !ok {
		return fmt.Errorf("config: unknown table %q", name)
	}
	rows, err := m.store.Load(ctx, name)
	if err != nil {
		return fmt.Errorf("config: load %s: %w", name, err)
	}
	tbl, err := def.build(rows)
	if err != nil {
		return fmt.Errorf("config: build %s: %w", name, err)
	}
	m.mu.Lock()
	m.tables[name] = tbl
	m.version[name]++
	m.mu.Unlock()
	return nil
}

// Of 类型化读取全局配置表：tab, ok := config.Of[config.CfgTask]()
// （Go 不支持泛型方法，故为包级函数；内部走全局单例 Configs）
func Of[T Table]() (T, bool) {
	var zero T
	if Configs == nil {
		return zero, false
	}
	Configs.mu.RLock()
	defer Configs.mu.RUnlock()
	v, ok := Configs.tables[zero.TableName()]
	if !ok {
		return zero, false
	}
	t, ok := v.(T)
	return t, ok
}

// Version 表的刷新次数（GM 反馈/客户端同步配置版本用）
func (m *Manager) Version(name string) int64 {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.version[name]
}

// Names 已注册表名列表
func (m *Manager) Names() []string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	names := make([]string, 0, len(m.defs))
	for name := range m.defs {
		names = append(names, name)
	}
	return names
}
