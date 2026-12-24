# 远程协助
> 模块职责：没有配对过的电脑凭验证码或固定密码进入本机，两端核对时都不发送密码原文
> 代码位置：`apps/remote-control/src/assist/`、`apps/remote-control/src/node/assist.rs`
> 界面位置：`apps/remote-control/src/lobby/ui/assist.rs`、`apps/remote-control/src/lobby/visit.rs`

## 目录结构
```text
apps/remote-control/src/assist/secret.rs         生成验证码与固定密码，计算 Argon2id 结果
apps/remote-control/src/assist/exchange.rs       SPAKE2 核对与两端消息格式
apps/remote-control/src/assist/limiter.rs        连续输错后的暂停时间
apps/remote-control/src/assist/find_id.rs        9 位设备 ID 与公共节点上的登记地址
apps/remote-control/src/assist/share.rs          组装和解析 "复制并分享" 的文字
apps/remote-control/src/assist/password_file.rs  被控端保存固定密码的核对依据
apps/remote-control/src/assist/vault.rs          控制端加密保存记住的固定密码
apps/remote-control/src/assist/recent.rs         最近连接列表，不含密码
apps/remote-control/src/node/assist.rs           节点侧流程：核对、临时许可、按设备 ID 查找
```

## 流程
```ascii
控制端                                                   被控端
  |  三种目标：局域网设备、分享文字里的地址、设备 ID       |
  |------------- 连接，出示设备身份证明 ------------------>|  关着或暂停中就拒绝
  |<------------ 每种密码的盐和 SPAKE2 消息 ---------------|
  |  用输入的内容算 Argon2id，再算 SPAKE2                  |
  |------------- SPAKE2 消息和自己的核对值 --------------->|  不对就记一次输错
  |<------------ 被控端的核对值、名字和地址 ---------------|  登记 120 秒的临时许可
  |  核对值不对说明对方不知道密码，断开                    |
  |------------- 启动会话窗口，正常连接 ------------------>|  显示提示条
```

## 两种密码
| 项目 | 验证码 | 固定密码 |
| --- | --- | --- |
| 默认 | 打开，开关是 "允许协助" | 关闭，有自己的开关 |
| 内容 | 8 位大写字母和数字，不含 `I`、`O`、`0`、`1` | 程序先给 10 位随机，可以改成 8 到 64 位，要同时有字母和数字 |
| 有效期 | 协助结束后换，24 小时换，可以手动换 | 一直有效，直到修改或关闭 |
| 控制端能否记住 | 不能 | 能 |
| 被控端保存什么 | 不写进磁盘 | 盐和 Argon2id 结果 |
| 控制端保存什么 | 不保存 | macOS 用 AES-256-GCM 加密，密钥由设备密钥文件算出；Windows 用系统的 DPAPI 加密。都不用钥匙串 |

## 规则
1. 没有配对过的电脑不出示密码，直接拒绝，被控端不弹窗。拒绝原因用连接关闭码 `34` 表示。
2. 两种密码共用一份输错次数，不分来源。连续输错 5 次暂停 10 分钟，之后每输错一次时间加倍，最长 24 小时。固定密码通过，或 24 小时没有再输错，就重新计数。验证码通过只在没有启用固定密码时重新计数，避免拿到过验证码的人反复猜固定密码。暂停期间配对过的电脑照常能连。
3. 设备 ID 只用来找到电脑，不能证明对方是谁。公共节点上的登记地址只由设备 ID 算出，冒充的人拿不到密码，也通不过核对。
4. 两端的设备公钥写进 SPAKE2 的计算过程，中间的人转发消息会核对不过。
5. 用密码进来的电脑能看画面、操作键鼠、同步剪贴板和传文件，不能打开终端、执行命令，也不会自动变成 "我的设备"。
6. 断线后 120 秒内可以自动重连，不用再输。正常结束后许可立即取消。
7. 换验证码不影响已经连上的协助。关掉 "允许协助" 会断开用验证码进来的会话，修改或关闭固定密码会断开用固定密码进来的会话。

## 节点命令
界面和命令行都通过 `desklink ctl` 使用的本机接口调用，字段用制表符分隔：

| 命令 | 作用 |
| --- | --- |
| `visit <目标> <密码>` | 核对一次，成功返回设备公钥、用的是哪种密码、对方名字；密码不对时以 `wrong-secret: ` 开头 |
| `renew-code` | 换验证码 |
| `save-password <密码>` | 保存固定密码 |
| `share-address` | 返回本机地址，用于分享文字 |
| `set allow-assist 0\|1`、`set allow-password 0\|1` | 两个开关 |

`peek` 返回的 `assist` 行依次是：允许协助、验证码、设备 ID、固定密码开关、有没有设置固定密码、还要暂停多少秒。

## 测试
- `cargo test -p remote-control --bin desklink assist`：核对、限次、解析、保存，以及两个节点在本机互相核对。
- `cargo test -p remote-control --bin desklink -- --ignored a_device_id_finds_the_host_over_the_public_relays`：要联网，只凭设备 ID 找到对方。
- `tools/vm_assist.py`：Mac 控制 Windows 虚拟机，检查弹窗、提示条、旧密码失效、暂停和日志。
