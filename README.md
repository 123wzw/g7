# eBPF System Performance Monitor

基于 Go (eBPF) + React + WebAssembly (Rust) 构建的高性能系统性能监控工具。

## 架构概览

```
┌──────────────────────────────────────────────────────────────────┐
│                        Frontend (React)                          │
│  ┌─────────────┐  ┌─────────────┐  ┌─────────────┐              │
│  │ Flame Graph │  │  Heatmap    │  │ Process List│              │
│  └──────┬──────┘  └──────┬──────┘  └──────┬──────┘              │
│         │                │                │                     │
│         └────────────────┴────────────────┘                     │
│                          │                                       │
│                  ┌───────┴───────┐                               │
│                  │  WASM (Rust)  │  调用栈解析、火焰图构建       │
│                  └───────┬───────┘                               │
│                          │                                       │
│                  ┌───────┴───────┐                               │
│                  │  WebSocket    │  实时数据推送                 │
│                  └───────┬───────┘                               │
└──────────────────────────┼───────────────────────────────────────┘
                           │
┌──────────────────────────┼───────────────────────────────────────┐
│                      Go Backend                                  │
│  ┌─────────────┐  ┌─────────────┐  ┌─────────────┐              │
│  │  Aggregator │  │   API / WS  │  │  InfluxDB   │              │
│  └──────┬──────┘  └──────┬──────┘  └──────┬──────┘              │
│         │                │                │                     │
│  ┌──────┴────────────────┴────────────────┴──────┐              │
│  │              Perf Buffer Reader               │              │
│  └───────────────────────┬───────────────────────┘              │
└──────────────────────────┼───────────────────────────────────────┘
                           │
┌──────────────────────────┼───────────────────────────────────────┐
│                   Linux Kernel (eBPF)                            │
│  ┌─────────────┐  ┌─────────────┐  ┌─────────────┐              │
│  │ sched_switch│  │  syscalls   │  │  mm/mmap    │  Tracepoints │
│  └──────┬──────┘  └──────┬──────┘  └──────┬──────┘              │
│         │                │                │                     │
│  ┌──────┴────────────────┴────────────────┴──────┐              │
│  │              BPF Maps / Perf Events           │              │
│  └───────────────────────────────────────────────┘              │
└──────────────────────────────────────────────────────────────────┘
```

## 技术栈

- **内核层**: eBPF (BPF CO-RE)，挂载 tracepoint 和 kprobe
- **用户态**: Go 1.21+，cilium/ebpf 库
- **数据存储**: InfluxDB 2.x (时序数据库)
- **通信**: WebSocket (gorilla/websocket)
- **前端**: React 18 + D3.js
- **高性能计算**: Rust + WebAssembly (wasm-bindgen)

## 功能特性

### 1. 实时性能监控
- **CPU 使用率**: 每个进程的用户态/内核态 CPU 时间
- **内存分配**: 追踪 mmap/munmap/brk 系统调用
- **系统调用统计**: 每个进程的系统调用频率和耗时

### 2. 交互式火焰图
- **调用栈可视化**: 内核态栈 + 用户态栈
- **交互操作**:
  - 点击节点向下钻取 (zoom)
  - 右键折叠/展开节点
  - 搜索高亮匹配节点
  - 路径面包屑导航
- **颜色区分**: 内核态（深蓝）/ 用户态（橙色）

### 3. CPU 热力图
- 按 CPU 核心显示负载分布
- X轴时间，Y轴核心编号，颜色表示负载百分比
- 支持历史数据回溯

### 4. 历史数据回放
- 预设时间范围: 15分钟 / 1小时 / 6小时 / 24小时 / 7天
- 自定义时间范围选择
- 回放速度控制: 0.25x / 0.5x / 1x / 2x / 4x / 8x

### 5. 进程列表
- 实时更新进程资源使用
- 按 CPU/内存 排序
- 搜索过滤

## 前置依赖

### 系统要求
- **Linux Kernel 5.4+** (支持 BPF CO-RE)
- **内核配置**:
  ```
  CONFIG_BPF=y
  CONFIG_BPF_SYSCALL=y
  CONFIG_BPF_JIT=y
  CONFIG_DEBUG_INFO_BTF=y
  CONFIG_KPROBES=y
  CONFIG_TRACEPOINTS=y
  CONFIG_PERF_EVENTS=y
  ```

### 工具链
- **Go**: 1.21+
- **Rust**: 1.70+ with `wasm32-unknown-unknown` target
- **Clang/LLVM**: 14+ (编译 eBPF)
- **Node.js**: 18+
- **Docker**: 20.10+ (可选，容器化部署)
- **libbpf-dev** 和 **libelf-dev**

### 安装 Rust WASM 目标
```bash
rustup target add wasm32-unknown-unknown
cargo install wasm-pack
```

## 快速开始

### 方式一：Docker Compose (推荐)

```bash
# 克隆项目
git clone <repository>
cd g7

# 启动所有服务
docker-compose up -d

# 查看日志
docker-compose logs -f backend

# 访问前端
open http://localhost:3000
```

### 方式二：本地构建运行

#### 1. 编译 eBPF 程序
```bash
make ebpf
```

#### 2. 编译 Rust WASM 模块
```bash
make wasm
```

#### 3. 编译 Go 后端
```bash
make backend
```

#### 4. 构建前端
```bash
make frontend
```

#### 5. 启动 InfluxDB
```bash
docker run -d \
  --name influxdb \
  -p 8086:8086 \
  -v influxdb-data:/var/lib/influxdb2 \
  influxdb:2.7
```

#### 6. 启动后端（需要 root 权限访问 eBPF）
```bash
sudo ./backend/profiler-server
```

#### 7. 启动前端开发服务器
```bash
cd frontend
npm start
```

## 配置说明

### 环境变量

| 变量 | 默认值 | 说明 |
|------|--------|------|
| `INFLUXDB_ADDR` | `http://localhost:8086` | InfluxDB 地址 |
| `INFLUXDB_TOKEN` | `my-token` | InfluxDB 访问令牌 |
| `INFLUXDB_ORG` | `my-org` | InfluxDB 组织名 |
| `INFLUXDB_BUCKET` | `profiler` | InfluxDB Bucket |
| `WEBSOCKET_ADDR` | `:8080` | WebSocket/HTTP 监听地址 |
| `SAMPLE_INTERVAL` | `100ms` | eBPF 采样间隔 |
| `AGGREGATE_INTERVAL` | `1s` | 数据聚合窗口 |
| `MAX_CONNECTIONS` | `100` | 最大 WebSocket 连接数 |

### InfluxDB 初始化
首次访问 `http://localhost:8086`，按照向导设置：
- Username: `admin`
- Password: `admin123456`
- Organization Name: `my-org`
- Bucket Name: `profiler`
- Copy 生成的 Token 到环境变量

## 使用说明

### 1. 实时监控
1. 启动后默认进入 **Overview** 页面
2. 查看系统整体 CPU、内存、进程数
3. 观察单核心 CPU 使用率柱状图

### 2. 火焰图分析
1. 切换到 **Flame Graph** 标签页
2. 等待栈样本数据累积（约10秒）
3. **交互操作**:
   - 🔍 搜索框输入函数名，高亮匹配节点
   - 👆 点击某个函数，向下钻取
   - 👉 右键点击，折叠/展开节点
   - 🧭 点击面包屑，返回上层

### 3. 热力图分析
1. 切换到 **Heatmap** 标签页
2. 观察各 CPU 核心的负载随时间变化
3. 颜色越深表示该核心在该时间点负载越高

### 4. 进程分析
1. 切换到 **Processes** 标签页
2. 点击表头按 CPU/内存排序
3. 使用搜索框过滤特定进程

### 5. 历史数据回放
1. 点击顶部时间范围选择器
2. 选择预设范围（如 "Last 1 hour"）或自定义
3. 点击 **▶ Play** 按钮开始回放
4. 使用速度控制调整回放速度

## 故障排除

### eBPF 加载失败

**错误**: `failed to load BPF program: permission denied`

**解决**:
```bash
# 需要 root 权限运行
sudo ./backend/profiler-server

# 或者设置 capabilities (仅 Linux)
sudo setcap cap_bpf,cap_sys_admin,cap_sys_ptrace,cap_perfmon+ep ./backend/profiler-server
```

**错误**: `BTF debug info is not available`

**解决**:
```bash
# 检查内核配置
zgrep CONFIG_DEBUG_INFO_BTF /proc/config.gz

# 安装内核调试符号包
# Ubuntu/Debian
sudo apt-get install linux-headers-$(uname -r)

# CentOS/RHEL
sudo yum install kernel-devel-$(uname -r)
```

### InfluxDB 连接失败

**错误**: `failed to ping InfluxDB: connection refused`

**解决**:
1. 确认 InfluxDB 容器正在运行: `docker ps | grep influxdb`
2. 检查端口映射: `docker port influxdb`
3. 验证 Token 是否正确:
   ```bash
   curl http://localhost:8086/api/v2/ping
   ```

### WebSocket 连接断开

**现象**: 前端显示 "Disconnected" 并自动重连

**排查**:
1. 检查后端日志: `docker-compose logs backend`
2. 确认防火墙未拦截 8080 端口
3. 检查浏览器控制台是否有 CORS 错误

### 火焰图无数据

**可能原因**:
1. 等待时间不足，栈样本还在累积
2. eBPF 加载失败，后端进入模拟模式（检查日志）
3. 进程过滤条件太严格，没有匹配的进程

**解决**:
```bash
# 查看后端日志确认 eBPF 状态
docker-compose logs backend | grep -i ebpf

# 应该看到: "eBPF profiler started"
# 如果看到: "Continuing without eBPF data collection (simulation mode)..."
# 说明 eBPF 加载失败，参考上面的 eBPF 故障排除
```

## 性能优化

### 降低采样开销
```bash
# 增大采样间隔（减少开销，降低精度）
export SAMPLE_INTERVAL=250ms
```

### 增加聚合窗口
```bash
# 增大聚合窗口（减少前端更新频率）
export AGGREGATE_INTERVAL=2s
```

### 限制追踪的进程
在 `ebpf/profiler.bpf.c` 中添加 PID 过滤：
```c
u32 pid = bpf_get_current_pid_tgid() >> 32;
if (pid != TARGET_PID) return 0;
```

## 开发指南

### 项目结构
```
g7/
├── ebpf/                  # eBPF 内核程序
│   ├── profiler.h         # 数据结构和 BPF Maps
│   └── profiler.bpf.c     # eBPF 追踪程序
├── backend/               # Go 后端
│   ├── cmd/server/        # 主程序入口
│   └── internal/
│       ├── ebpf/          # eBPF 加载和事件读取
│       ├── aggregator/    # 数据聚合
│       ├── storage/       # InfluxDB 存储
│       ├── websocket/     # WebSocket 服务
│       ├── api/           # REST API
│       ├── config/        # 配置
│       └── models/        # 数据模型
├── wasm/                  # Rust WebAssembly
│   └── src/lib.rs         # 调用栈解析和火焰图算法
├── frontend/              # React 前端
│   └── src/
│       ├── components/    # React 组件
│       └── utils/         # WASM 加载、WebSocket、API
├── docker/                # Docker 配置
├── Makefile               # 构建脚本
└── docker-compose.yml     # 编排文件
```

### 本地开发流程
1. 修改 eBPF 代码 → `make ebpf`
2. 修改 Rust 代码 → `make wasm`
3. 修改 Go 代码 → `make backend`
4. 修改前端代码 → 自动热重载

### 常见修改点

**添加新的追踪点** (`ebpf/profiler.bpf.c`):
```c
SEC("kprobe/some_kernel_function")
int BPF_KPROBE(trace_some_function) {
    // 收集数据
    bpf_perf_event_output(ctx, &events, BPF_F_CURRENT_CPU, &data, sizeof(data));
    return 0;
}
```

**添加新的前端图表** (`frontend/src/components/`):
```javascript
import { useWebSocket } from '../utils/websocket';

function MyChart() {
  const { data } = useWebSocket('aggregated');
  // 使用 D3 或 Recharts 绘制
}
```

## 许可证

MIT License

## 贡献

欢迎提交 Issue 和 Pull Request！
