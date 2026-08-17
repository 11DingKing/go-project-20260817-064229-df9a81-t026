# evimpact — 电动化转型影响评估工具

evimpact 是一款本地运行的科学计算工具，用于评估汽车电动化转型对车企与零部件供应商**产能、用工与投资**的影响。输入为各国乘用车注册量、本土产量、能源价格与就业人数等结构化表格数据；工具完成数据清洗、统计分析、场景仿真，并输出分国别的注册量份额、产量结构与就业变动对比表及趋势图。

整个流程完全离线、**仅依赖 Go 标准库**，相同输入与参数下结果严格可复现，并支持中断后从已保存的中间结果继续计算。

## 功能概览

- **数据解析** (`internal/dataparse`)：读取 CSV，识别单位后缀（`_k`/`_m`），逐单元格记录解析错误。
- **数据清洗** (`internal/clean`)：按 (国家, 年份) 去重合并、跨年线性插值补全缺失值、标记异常值；缺失超阈值或数值越界（低于下界）的行被**逐行拒绝并报错**。
- **统计分析** (`internal/stats`)：计算 BEV / PHEV / 整体电动化占比、注册量/电动化/就业的同比增速，并汇总各国基线指标与历史 CAGR。
- **场景仿真** (`internal/sim`)：按用户配置的电动化渗透率、能源成本弹性、电池项目投资额做逐年数值投影，含固定随机种子的蒙特卡洛不确定性区间。
- **结果汇总** (`internal/report`)：生成注册量份额、产量结构、就业变动三张对比表（文本对齐表格 + CSV）与 ASCII 趋势柱状图。
- **状态恢复** (`internal/state`)：分阶段原子写入 JSON 检查点；输入指纹变化时自动失效旧状态，`-resume` 跳过已完成阶段。

## 项目结构

```
evimpact/
├── go.mod                  # module evimpact, go 1.26（无 toolchain，仅标准库）
├── config.json             # 示例配置：场景参数 + 清洗阈值/边界
├── Dockerfile              # 多阶段构建，支持 amd64/arm64
├── README.md
├── examples/
│   └── sample-data.csv     # 5 国 2018–2022 示例数据
├── cmd/evimpact/
│   └── main.go             # 入口：编排 解析→清洗→统计→仿真→报告，支持 -resume
└── internal/
    ├── dataparse/  (schema.go, parse.go)        # CSV 解析与数据模型
    ├── clean/      (clean.go)                   # 去重、插值、异常、拒绝
    ├── stats/      (stats.go)                   # 占比与同比增速
    ├── sim/        (sim.go)                     # 场景仿真 + 蒙特卡洛
    ├── report/     (report.go)                  # 表格与趋势图
    └── state/      (state.go)                   # 检查点与恢复
```

生产包 7 个，生产 Go 文件 8 个，测试文件 6 个，有效测试函数 27 个。

## 输入格式

CSV（首行为表头），必需列：`country`、`year`；数值列：`total_reg`、`bev_reg`、`phev_reg`、`domestic_prod`、`energy_price`、`employment`。列名可带单位后缀：

| 后缀 | 含义 | 转换 |
|------|------|------|
| `_k` / `_thousands` | 千 | ×1000 |
| `_m` / `_millions` | 百万 | ×1e6 |
| （无） | 原值 | ×1 |

缺失单元格留空即可，清洗阶段会按国别跨年插值；数值越界或缺失过多会被拒绝。

## 配置 (`config.json`)

```json
{
  "input_file": "examples/sample-data.csv",
  "output_dir": "output",
  "state_dir": "output/state",
  "scenario": {
    "target_penetration": 0.55,   // 目标电动化渗透率（EndYear 达成）
    "energy_elasticity": 0.12,    // 能源价格对采用的弹性
    "investment_usd": 5000000000, // 电池项目投资额
    "start_year": 2023, "end_year": 2030,
    "seed": 42,                   // 固定随机种子
    "monte_carlo_runs": 1000,
    "energy_price_growth": 0.03
  },
  "cleaning": {
    "missing_threshold": 0.5,     // 缺失占比超过则拒绝该行
    "bounds": { "total_reg": {"min": 0, "max": 60000000}, "..." : {} }
  }
}
```

## 启动方式

```bash
# 全量计算
go run ./cmd/evimpact -config config.json

# 中断后从检查点恢复（跳过已完成阶段）
go run ./cmd/evimpact -config config.json -resume

# 编译二进制
go build -o evimpact ./cmd/evimpact
./evimpact -config config.json
```

输出写入 `output_dir`：

| 文件 | 内容 |
|------|------|
| `report.txt` | 三张对齐对比表 + ASCII 趋势图 |
| `report.csv` | 三张表的机器可读 CSV |
| `parse_errors.json` | 解析阶段逐单元格错误（有错误时生成） |
| `rejections.json` | 被拒绝的行及原因（有拒绝时生成） |
| `state/` | 各阶段 JSON 检查点 + manifest |

## 仿真模型

- 电动化渗透率向 `target_penetration` 线性收敛，并用能源价格弹性修正；
- 电池投资转化为产能增长（`investProdEff`）与直接就业（`jobsPerUSD`）；
- 就业变动 = ICE 岗位流失（`iceDisplace`）− EV 岗位创造（`evCreate`）+ 投资岗位；
- 蒙特卡洛对渗透率与弹性做 ±5% 扰动，输出 BEV 占比的 p5/p95 区间；随机种子固定，**完全可复现**。

## 测试方法

```bash
go test -timeout=120s -count=1 ./...
go test -race -count=1 ./internal/...
```

测试覆盖：正常路径、错误路径（解析错误/拒绝）、状态迁移与恢复、可复现性（同种子两次结果逐行相等、不同种子不确定性区间不同）、数值边界（占比 ∈ [0,1]、零基线跳过）。

## Docker

使用多阶段构建，最终镜像仅含静态二进制与示例数据，支持 `amd64` / `arm64`：

```bash
# 构建镜像
docker build -t evimpact:latest .

# 运行（将结果挂载到宿主 output 目录）
docker run --rm -v "$PWD/output:/work/output" evimpact -config /config.json

# 中断恢复
docker run --rm -v "$PWD/output:/work/output" evimpact -config /config.json -resume

# 多架构构建
docker buildx build --platform linux/amd64,linux/arm64 -t evimpact:latest .
```

构建镜像固定为 `golang:1.26`（非 latest），运行镜像为 `alpine:3.20`；最终镜像仅保留可执行入口，无多余运行时文件。

## 可复现性与失败恢复

- **可复现**：仿真使用固定随机种子与确定性公式，相同输入与参数产生逐字节相同的输出（已通过两次独立运行 diff 验证）。
- **失败恢复**：每个阶段完成后原子写入检查点；`-resume` 跳过已完成阶段，输入指纹（输入数据 + 场景 + 清洗参数的 SHA-256）变化时自动丢弃过期状态。
