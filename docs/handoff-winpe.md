# 交接：让 WinPE 挂上本项目的共享

> 历史交接记录：写于服务层/界面层尚未合仓、库 fork 还是 `go-smb-server` 的时期。
> 当前状态与补丁清单以 `docs/findings.md` 为准。

写给接手的下一个 AI。目标单一、证据齐全、假设已排过一轮——先把本文读完再动手，别重走弯路。

## WinPE 挂载结果

WinPE 已用独立运行的 `github.com/3xport/servesmb`（`7fe865e904fc14dbc57369a3758b9c0e773722ca`）挂载 `\\192.168.5.1\pxe`。抓包确认方言为 SMB 3.1.1，认证及 `TREE_CONNECT` 均成功。集成版的验证见 [实测记录](findings.md)。

以下是原 `go-smb-server` 后端的排查记录。

## 旧后端的失败症状

WinPE 能通过 SMB1→SMB2 垫片协商成功（`0x0210`）、能发出 SESSION_SETUP，**我们回了合法的
NTLMSSP challenge（`STATUS_MORE_PROCESSING_REQUIRED`），客户端却不再发第二帧**，60 秒后
自己 RST，`net use` 报 **错误 53（ERROR_BAD_NETPATH）**。卡点在我们那条 challenge 响应能否被
Windows 的 SSPI 接受，尚未确证。

## 环境

| 项 | 值 |
| --- | --- |
| 服务端 | Linux，`192.168.5.1:445`，本项目二进制 |
| 客户端 | WinPE，`192.168.5.3`（Win10/11 内核，WIM 名 `win10_zyb_01_*`） |
| 共享 | `pxe` → `/srv/pxe`，只读，用户 `pxe`，口令 `pxe` |
| 客户端命令 | `net use \\192.168.5.1\pxe /user:pxe pxe` |
| 本仓 | `<工作目录>/smbshare`（当时是独立界面仓，现为 `github.com/KiLiMe/smbshare`） |
| 库 fork | 当时 fork 的 `go-smb-server`（现已改用 `KiLiMe/servesmb`，见 `findings.md`） |
| Samba 源码（查阅用） | 本地临时检出的 Samba 源码（`source3/smbd/smb2_negprot.c`、`smb2_sesssetup.c`、`libcli/smb/smbXcli_base.c`、`auth/gensec/spnego.c`） |

起服务的现场命令（别用 `pkill -f`，会杀掉自己那条命令行，用 `-x`）：

```bash
cd <工作目录>/smbshare
sudo pkill -x smbd; sleep 1
sudo env SMBSHARE_PASS=pxe SMBSHARE_DATA=/tmp/smbdtest SMBSHARE_DEBUG_SMB1=1 \
  nohup build/linux-amd64/smbd serve -dir /srv/pxe -addr :445 -user pxe > /tmp/tN.log 2>&1 &
```

`SMBSHARE_DATA=/tmp/smbdtest` 是临时配置目录，**不要**指向 `data/`，那是用户界面保存的配置。

## 当前证据（最新一轮日志）

```
[smb] 首帧 155 字节：ff534d42 72 ...          ← SMB1 多协议协商（PE 的第一帧）
[in]  conn=2 cmd=0x0000 flags=0x0 104 字节     ← 垫片换成的 SMB2 协商
[negotiate] 选中 0x0210（客户端给 [0202 0210]）
[out] conn=2 cmd=0x0000 status=0x00000000 158 字节
[in]  conn=2 cmd=0x0001 flags=0x0 162 字节     ← 客户端发 SESSION_SETUP（这一步活着）
[out] conn=2 cmd=0x0001 status=0xc0000016 191 字节：SPNEGO NegTokenResp
```

`0xc0000016` = `STATUS_MORE_PROCESSING_REQUIRED`，191 = 64 头 + 8 体 + 119 安全缓冲，安全缓冲解析：

```
a1 75                         NegTokenResp
  30 73                       SEQUENCE
    a0 03 0a 01 01            negState = accept-incomplete
    a1 0c 06 0a 2b0601040182 370202 0a   supportedMech = NTLMSSP
    a2 5e 04 5c <92 字节 NTLMSSP challenge>
```

challenge 的 `NegotiateFlags = 0x60888235`（Samba 参考值 `0xE28A8235`，多 `NEGOTIATE_56` 与
`0x00080000`）、`TargetName = SMBSHARE`、`TargetInfo` 只有 `MsvAvNbDomainName` + EOL。
响应头 `credit=1`、`sessionId=1`、`messageId=1`、`flags=0x1`，形状都对。

随后**没有任何 `[in]`**，60 秒后四条连接一起 `connection reset by peer`（客户端主动放弃）。
`conn=2/3/4/5` 四条连接（第一条走垫片，后三条是 PE 自己另开的原生 SMB2）表现完全一致。

## 已提交的库补丁

> 历史：当时 fork 的是 `go-smb-server` 的 `smb1-negotiate` 分支；后来补丁转到
> `servesmb` fork（`KiLiMe/servesmb`），当前清单见 `docs/findings.md`。

fork 分支 `smb1-negotiate`，五个 tag，当时的 `go.mod` 的 `replace` 指向它们：

| tag | 提交 | 内容 |
| --- | --- | --- |
| `.1` | `41a0a1b` | `smb/transport` 加垫片：首帧是 SMB1 多协议协商就整帧换成一个等价的 SMB2 NEGOTIATE，交给库自己的协商流程 |
| `.2` | `7045736` | 协商响应带 SPNEGO 机制列表（`ntlmssp.MechListToken()`，30 字节 NegTokenInit，只声明 NTLMSSP）——原来 `SecurityBuffer` 是空的 |
| `.3` | `8888213` | 按客户端声明的方言提交，不再一律报 `0x0302` |
| `.4` | `604c7d2` | `SMBSHARE_DEBUG_SMB1` 增加首帧原文与解析结果 dump |
| `.5` | `0cae678` | 支持 2.0.2/2.1，修四处协议细节（见下） |

`.5` 的四处（都用 `smbclient -m <方言>` 矩阵定位，修前 2.0.2/2.1/3.0 全部 `tree connect failed`）：

1. `VALIDATE_NEGOTIATE_INFO` 响应必须**正好 24 字节**：`Capabilities(4)+Guid(16)+SecurityMode(1)+保留(1)+Dialect(2)`。
   它没有 `DialectCount`，和请求结构不同——照着请求写会返回 26 字节，客户端判 `INVALID_NETWORK_RESPONSE`
   并以「树连接失败」报出来（Samba 调用点 `smb2cli_tcon.c:301`）。
2. 该响应的方言必须取**连接协商出来的方言**，不能用服务端全局最高方言（原实现用了 `c.srv.dialect`）。
3. 2.x 的签名密钥就是**会话密钥本身**（不走 SP800-108 派生），算法固定 HMAC-SHA256；3.x 才是 AES-CMAC。
4. HMAC-SHA256 验签必须把消息里的签名字段当**零**来算（原实现整条回填）。

附带：2.x 的会话响应不再下发 `NEGOTIATE_VERSION`（那是 3.1.1 才有），2.0.2 的协商响应 caps 修正为按字面值写。

## 未提交的工作区改动

**fork**（`git status` 显示 `M smb/server/server.go`）：

- `connSeq atomic.Uint64` + 每连接编号（日志里 `conn=N`）
- `[in]` 行改为打印整帧十六进制（含 SESSION_SETUP body）
- 协商方言上限临时改成 `wire.DialectSMB21`（**实验用，验证完要撤**）
- `go.mod` 仍是本地 `replace`，发布前改回 tag

**本仓**（`M AGENTS.md docs/architecture.md docs/findings.md go.mod go.sum`，`?? share/smb1_negotiate_test.go`）：

- `share/smb1_negotiate_test.go`：三条测试（协商升级到 SMB2、`SecurityBufferLength > 0`、非协商帧不回应）
- `go.mod` 的 `replace` 指向本地 fork 路径（改回 tag 见「清理」）
- `AGENTS.md` 约定第 10 条：依赖补丁走 fork + replace，每个补丁必须有本仓测试锁住
- `docs/architecture.md`、`docs/findings.md`：垫片机制、库覆盖盲区

**注意**：`docs/findings.md:64` 那句「不解析 SMB1 body——方言表对结果没影响」**是错的**，已证伪，见下节。

## 已证伪的假设（别再试）

1. **「方言表对结果没影响，一律报最高档」**——错。SMB1 NEGOTIATE 的 body 里方言表是**字符串数组**
   （`WordCount=0` 后是 `ByteCount`，然后 ASCII 方言名，如 `PC NETWORK PROGRAM 1.0`、`SMB 2.002`、
   `SMB 2.???`），不是 WORD 数组。库换帧时必须解析它并只报客户端列过的方言。
   那台 PE 的清单停在 `SMB 2.002` / `SMB 2.???`（Win7 内核时代），报 `0x0302` 会被直接掉头。
2. **「通配符 `SMB 2.???` 意味着随便挑」**——错。Windows 7 也发它，它只承诺到 2.1。
3. **「PE 收到协商响应后沉默」**——错，那是日志只 dump 首帧造成的错觉。它会发 SESSION_SETUP。
4. **「3.x 的 negotiate context（preauth/encryption/signing/netname/transport）是卡点」**——加压到 2.1
   后仍然失败，且 2.1 根本没有 context。已排除。
5. **「`SecBufLen=0` 是卡点，补上 SPNEGO 机制列表就好」**——补了（tag `.2`）仍失败。
6. **「跨包缺 import 变量，应该反过来写」**——被 JSON 缩进带进了陷阱，实际那个东西在另一文件里。

## 下一步（按信息量排序）

1. **解出 PE 那个 162 字节 SESSION_SETUP 请求里的 SPNEGO init**：`[in] ... ：<hex>` 现在有全文。
   看它列的机制（有没有 Kerberos 在前）、NTLMSSP `NegotiateFlags`（尤其有无 `KEY_EXCH` /
   `TIMESTAMP`）、有无 `negHints.hintName`。若客户端要求 `KEY_EXCH` 而我们 challenge 没回，
   SSPI 会凑不出签名会话密钥，症状正是「不报错、不继续、最后超时」。
2. **拿 Samba 服务端的同阶段响应逐字节对比**：`/tmp/samba-src/source3/smbd/smb2_sesssetup.c` +
   `auth/gensec/spnego.c` 的 `gensec_spnego_server_negTokenTarg`。差异只可能在
   `negState`/`supportedMech` 顺序/`TargetName`/`TargetInfo` 的 AV 对。
3. **给 challenge 补齐 AV 对**：`MsvAvNbComputerName`（才是「计算机名」，现在只给了 `NbDomainName`）、
   `MsvAvDnsComputerName`、`MsvAvTimestamp`。Windows 用 `NbComputerName` 做 NTLMv2 的 target info，
   缺它某些版本会拒。
4. **换路子绕开**：若 NTLM 这条路在 PE 上始终不通，考虑先让它走 **guest/空口令 + `SecurityMode=0`**，
   或者干脆在 PE 里用 `net use ... /user:"" ""` 观察是否有别的错误码变化——错误码变化本身也是信息。

## 构建/发布陷阱

- `Scripts/build.sh` 用的是**模块缓存**里的源码。`go.mod` 指 tag 时，fork 工作区的未提交改动
  **不会进二进制**——已经因此浪费过一轮「改了没生效」。
- 拉新 tag 时 `GOPROXY.cn` 会报 `stream error: stream ID 3; INTERNAL_ERROR`，用 `GOPROXY=direct`。
- 本机验证客户端：`smbclient -m SMB3_11 //127.0.0.1/pxe -U mk%pxe -c ls`，方言矩阵
  `SMB2_02 / SMB2_10 / SMB3 / SMB3_00 / SMB3_02 / SMB3_11`。

## 清理（交付前必做）

1. fork：撤掉 `DialectSMB21` 上限，撤掉未提交的调试打印（或整理成 `SMBSHARE_DEBUG_SMB1` 下的开关）。
2. 当时的 `go.mod`：`replace` 改回 fork 的 tag（现在是 `servesmb` 的 `v1.0.3-smb1refuse.3`）。
3. `docs/findings.md:64` 那句错的结论要改。
4. 保留的测试：`share/smb1_negotiate_test.go` 三条，以及 fork 里
   `smb/transport/smb1_dialects_test.go`、`smb/ntlmssp/spnego_mech_test.go`。
