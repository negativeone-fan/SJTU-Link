# SJTU Link

在 macOS 上用独立的 Chrome 窗口访问上海交通大学学术资源。阅读 ScienceDirect 论文时，优先使用 **CARSI 机构认证**。需要校园网 IP 时，可单独启动**学生 VPN**，让指定应用经本机 SOCKS5 代理访问校园资源。

这是非官方实验项目。使用者须拥有相应的 jAccount 和资源访问权限，并遵守学校与出版商的使用条款。项目不修改系统代理、路由、DNS 或 Clash 配置。

## 先读一篇 ScienceDirect 论文

准备好 Git、Python 3.9 或更新版本，以及安装在 `/Applications` 下的 Google Chrome。CARSI 模式无需编译 Go 程序，也无需将密码保存到本地。

```sh
git clone https://github.com/negativeone-fan/SJTU-Link.git
cd SJTU-Link
./bin/sjtu-reader carsi
```

1. 在临时 Chrome 窗口中，确认统一身份认证页域名为 `jaccount.sjtu.edu.cn`，再自行登录。
2. 如果登录后停在首页，在**同一窗口**打开[示例论文 1](https://www.sciencedirect.com/science/article/pii/S0021999126005413)，或粘贴要阅读的其他 ScienceDirect 文章链接。
3. 查看页面是否显示上海交通大学的机构名称和 **View PDF**。下载时将文件保存到常规下载目录。

登录入口参考[交大图书馆 ScienceDirect 数据库说明](https://old.lib.sjtu.edu.cn/f/database/database_detail.shtml?id=33)。启动器仅为临时 Chrome 进程指定直连。退出该进程后，启动器会清理临时浏览器配置。下次打开需要重新登录。

## 需要校园 IP 时使用学生 VPN

已在 Apple Silicon Mac 上验证。编译需要 Go 1.27.5 或更新版本。先在仓库根目录运行以下命令。

```sh
go mod download
CGO_ENABLED=0 go build -trimpath -mod=readonly -o bin/sjtu-academic .
./bin/sjtu-credentials
./bin/sjtu-reader vpn
```

钥匙串脚本会出现两次 `password` 提示。**第一次输入 jAccount 用户名，第二次输入密码**，两次均不回显。重新运行可更新凭据。VPN 窗口默认打开示例论文 1，可在地址栏改为[示例论文 2](https://link.springer.com/article/10.1023/A:1010933404324)或允许列表内的其他网址。

### 只启动本机代理

```sh
./bin/sjtu-academic serve 17898
```

看到 `READY` 后，在另一终端测试。省略端口时程序会打印系统分配的端口。按 Ctrl+C 退出。

```sh
curl -q --noproxy "" --proxy socks5h://127.0.0.1:17898 -I https://www.lib.sjtu.edu.cn/
```

使用 `socks5h` 让代理通过隧道解析目标域名。程序使用系统解析器查找 VPN 网关，目标域名则优先使用网关下发的 DNS，再尝试学校公布的 DNS。连接中断后，代理保留监听端口并有限次重连。已断开的 TCP 连接需要应用重新发起。

## 边界与排障

| 情况 | 处理方式 |
| --- | --- |
| ScienceDirect 显示 403 或只有购买入口 | 尝试 CARSI，在登录的同一窗口重开论文。403 本身不能确定订阅状态。 |
| 校园主页可访问，但部分站点打不开 | 代理只支持[允许列表](socks.go)内域名的 TCP 443 端口，拒绝 IP 字面量、UDP 转发与列表外域名。 |
| IEEE、ACM 或 Wiley 提示验证 | 遵循网站提示。出现异常流量限制时停止重试，必要时联系图书馆。 |
| VPN 登录或证书校验失败 | 检查学生 VPN 权限、钥匙串和系统时间，参阅[交大 VPN 使用说明](https://net.sjtu.edu.cn/info/1200/3296.htm)。请保留证书验证。 |

- SOCKS5 仅绑定 `127.0.0.1`，无额外密码。本机其他进程也可能使用该端口。用完请关闭，避免用作全局代理。
- VPN 模式通过 macOS 的 `security` 工具读取 `sjtu-link.username` 和 `sjtu-link.password`。可在“钥匙串访问”中搜索并删除这两个条目。凭据在运行时进入进程内存。
- 终端可能显示目标域名、DNS 和网关地址。提交问题时请先移除个人信息、Cookie、登录链接和网络日志中的敏感字段。

## 引用与访问验证

以下两篇论文分别用于验证机构登录和 PDF 下载。仓库只提供文献引用与链接，全文访问取决于个人权限和学校订阅。

1. He, J., Liu, X., & Xu, J. (2026). **Self-composing neural operators for high-frequency and multiscale PDE surrogates**. *Journal of Computational Physics*, 115189. [DOI](https://doi.org/10.1016/j.jcp.2026.115189) · [ScienceDirect](https://www.sciencedirect.com/science/article/pii/S0021999126005413) · [arXiv 预印本](https://arxiv.org/abs/2508.20650)。经 CARSI 登录后，测试者确认页面显示上海交通大学并可打开出版商 PDF。
2. Breiman, L. (2001). **Random Forests**. *Machine Learning*, **45**, 5–32. [DOI](https://doi.org/10.1023/A:1010933404324) · [Springer Nature Link](https://link.springer.com/article/10.1023/A:1010933404324)。学生 VPN 测试中页面显示上海交通大学，下载的 PDF 共 28 页。

## 开发与测试

```sh
go mod verify
go vet ./...
go test ./...
(cd third_party/swan && go test ./...)
./offline/run.sh
```

先缓存依赖再运行离线测试。离线脚本在临时副本中使用虚构身份和临时证书，覆盖 IKEv2、PEAP、ESP 双向传输和异常拒绝。若需验证真实重连，执行 `./bin/sjtu-academic reconnect-test`，该命令会登录两次并主动关闭本次测试的 UDP 连接。

### 实现与致谢

- 设计参考 [SII Link](https://github.com/hopecommon/sii-link) 的独立客户端思路。此处采用交大学生 VPN 的 IKEv2 和 EAP-PEAP。
- [third_party/swan](third_party/swan) 基于 [wsm25/swan v0.2.0](https://github.com/wsm25/swan/tree/0c9833a75ffa28767393a4f39d472ba6ad2b51fb)，保留[上游 MIT 许可证](third_party/swan/LICENSE)。本地修改包括固定网关和认证服务器身份、要求网关签名、调整 PEAP 读写与退出流程、修正 ESP 对齐。该目录内的上游文档仅供参考。
- 使用 [gVisor](https://github.com/google/gvisor) 的用户态 TCP/IP 栈，无需创建系统 TUN 设备。依赖版本见 [go.mod](go.mod)。
