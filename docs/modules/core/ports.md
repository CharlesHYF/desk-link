# 弹性端口模块（ports）
> 模块职责：由基准端口推导 Sunshine 整组端口，并在候选基准中选出全部空闲的一组
> 负责人：Claude Opus 5.5
> 所属应用：packages/core（共享库，被 host-service 引用）
> 关联表：无
> 关联服务：后续由 host-service 在启动 desk-link-sunshine 前调用
> 需求来源：docs/prd.md 3.13 端口与网络、docs/notes.md 执行方决定的数值

## 推导端口组
### 功能描述
Sunshine 只配置一个基准端口 P，其余端口按固定偏移推导：TCP P-5、P、P+1、P+21；UDP P+9、P+10、P+11。P+1 是 Sunshine 管理网页端口，只在本机回环上监听，不转发。

### 接口信息
| 项 | 值 |
| --- | --- |
| 包 | `github.com/CharlesHYF/desk-link/packages/core/ports` |
| 函数 | `func DerivePortSet(base int) (PortSet, error)` |

### 入参要求
| 参数名 | 类型 | 必填 | 校验规则 | 说明 |
| --- | --- | --- | --- | --- |
| base | int | 是 | 1029 到 65514 | 基准端口，范围保证推导结果都落在 1024 到 65535 |

### 返回
| 字段 | 类型 | 说明 |
| --- | --- | --- |
| Base | int | 基准端口 |
| TCP | [4]int | P-5、P、P+1、P+21 |
| UDP | [3]int | P+9、P+10、P+11 |

示例：`DerivePortSet(47989)` 返回
```json
{
	"Base": 47989,
	"TCP": [47984, 47989, 47990, 48010],
	"UDP": [47998, 47999, 48000]
}
```

### 异常与错误码
| 错误 | 触发条件 | 处理方式 |
| --- | --- | --- |
| `ErrBaseOutOfRange` | base 小于 1029 或大于 65514 | 返回包装后的错误，调用方用 `errors.Is` 判断 |

## 候选基准端口
### 功能描述
被控端不使用 Sunshine 默认的 47989，给用户自己的 Sunshine 留位置。候选从 48989 起每次加 100，共 20 个，到 50889 为止；步长 100 保证相邻两组 P-5 到 P+21 不重叠，全部候选覆盖 48984 到 50910。

### 接口信息
| 项 | 值 |
| --- | --- |
| 函数 | `func CandidateBases() []int` |
| 常量 | `FirstCandidateBase = 48989`、`CandidateStep = 100`、`CandidateCount = 20`、`StandardBase = 47989` |

### 返回
按顺序排列的 20 个基准端口：48989、49089、49189 ... 50889。

## 选择端口组
### 功能描述
每次启动 desk-link-sunshine 前调用。上次使用的基准端口整组空闲就沿用，否则按候选顺序取第一组全部空闲的；全部不空闲时返回错误，设置页"网络"据此提示用户，本机不可被控。

### 接口信息
| 项 | 值 |
| --- | --- |
| 函数 | `func SelectPortSet(previousBase int, isFree func(PortSet) bool) (PortSet, error)` |

### 入参要求
| 参数名 | 类型 | 必填 | 校验规则 | 说明 |
| --- | --- | --- | --- | --- |
| previousBase | int | 否 | 0 表示没有上次记录；超出范围时忽略 | 上次写入 Sunshine 配置的基准端口 |
| isFree | func(PortSet) bool | 是 | 不为 nil | 判断整组 TCP 与 UDP 端口是否全部空闲，由调用方实现真实探测 |

`isFree` 由调用方注入，本模块只负责选择顺序，不直接占用端口，便于单元测试覆盖全部分支。

### 返回
| 字段 | 类型 | 说明 |
| --- | --- | --- |
| PortSet | PortSet | 选中的端口组 |
| error | error | 全部不空闲时为 `ErrNoFreePortSet` |

### 业务流程
```text
SelectPortSet(previousBase, isFree)
  |
  +-- previousBase 合法且 isFree(上次端口组) ---------> 返回上次端口组
  |
  +-- 依次检查 48989, 49089, ... 50889
  |     +-- isFree(候选端口组) ------------------------> 返回该候选
  |
  +-- 20 个候选都不空闲 -------------------------------> ErrNoFreePortSet
```

### 异常与错误码
| 错误 | 触发条件 | 处理方式 |
| --- | --- | --- |
| `ErrNoFreePortSet` | 上次端口组与 20 个候选都不空闲 | 设置页提示"找不到可用端口，请检查是否有其他程序大量占用 48984 到 50910 之间的端口"，本机不可被控 |

## 测试
单元测试在 `packages/core/ports/ports_test.go`，用例清单见 `test_cases/core/unit/ports_test_cases.md`。

## RemoteAPIPort
`ports.RemoteAPIPort`（47980）是 DeskLink ConnectRPC 接口在被控端 tailnet 地址上的监听端口，固定不随 Sunshine 基准端口变化，控制端与手机端按这个端口连接。它不在 Sunshine 的端口组（TCP 47984、47989、47990、48010，UDP 47998 至 48000）内，也不在候选基准端口 48989 起的范围内。
