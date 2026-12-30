# food4agent apps

全栈站点，架构与 [fullstack-app-template](https://github.com/xiaolinbenben/fullstack-app-template) 相同。命令在 `apps/` 目录里执行。

公共首页提供公共技能、个人技能、GEO 服务、Wiki 和 Agent API 介绍。管理端使用 `admin` 和首次部署终端打印的密码登录。

本地地址：

- 公共前端：<http://localhost:3000/>
- 管理端：<http://localhost:5173/admin/>
- Go 服务：<http://localhost:8888/>

## 技术栈

- 公共前端：React + Vite + TypeScript + Tailwind CSS v4 + BoldKit
- 管理端：React + Vite + Ant Design + `@ant-design/pro-components`
- 后端：Go + Gin + GORM + SQLite
- 账号控制台在公共前端，组件沿用 neobrutalism：粗边框、硬阴影、按下位移
- 部署：网站和运营程序各自编译为 Linux 二进制，由 systemd 独立启动

开发时前后端分开运行。部署时 `go:embed` 把两套前端打进同一个二进制。数据库是进程旁边的 SQLite 文件。

## 项目结构

```text
agents/                 # 独立的 Skill、GEO、Ops 定时任务
web/                    # 公共前端，访问 /
admin/                  # 管理端，访问 /admin/
server/cmd/server/      # Go 程序入口
server/internal/config/ # 环境变量配置
server/internal/database/ # GORM 连接和迁移
server/internal/model/  # GORM 模型
server/internal/store/  # 查询
server/internal/httpapi/ # Gin 路由和静态资源
server/internal/middleware/
server/internal/response/
server/web/dist/        # 两套前端的构建产物
../scripts/             # 仓库根目录下的安装、部署和备份脚本
```

## 本地开发

安装依赖（需要 pnpm 11）：

```bash
corepack enable
make install
```

在本地执行以下命令。首次初始化会在终端打印管理员账号 `admin` 的随机密码，请当场保存。重启沿用原密码。

```bash
make server-dev
```

没有 `apps/.env` 且未传入环境变量时，开发命令使用独立目录 `server/data-local/`，仅为新开发库生成本地密钥。要访问已有库，使用该库配套的 `SQLITE_PATH` 和原 `ENCRYPTION_KEY`。

在另外两个终端启动前端：

```bash
make web-dev
make admin-dev
```

公共前端在运行时请求 Go 服务的技能索引和文件。管理后台和个人控制台都从服务端读取预置分类。

开发地址：

- 公共前端：`http://localhost:3000/`
- 管理端：`http://localhost:5173/admin/`
- GEO：`http://localhost:3000/geo`
- Go 服务：`http://127.0.0.1:8888/`
- 健康检查：`http://localhost:8888/healthz`

两个 Vite 开发服务器都会将 `/backend-api`、公开 `/api` 和 `/healthz` 通过同源代理转发到 `http://127.0.0.1:8888`，因此本地开发不需要给 Gin 添加 CORS 白名单，也不需要额外的前端 `.env` 文件。启动 Go 服务后，再分别运行 `make web-dev` 和 `make admin-dev` 即可。

## Wiki 内容维护

[Wiki 首页](http://localhost:3000/wiki) 和文章由 Go 读取 SQLite 后输出完整 HTML。首次启动自动导入三篇指南。Vite 开发模式将 Wiki 转发给 Go，需要先构建公共前端并启动服务。通过 [Wiki 管理](http://localhost:5173/admin/wiki) 查看文章版本、引用证据及来源。

## 智能运营

[配置和部署运营程序](agents/README.md) 后，使用 [Agent 管理](http://localhost:5173/admin/jobs) 调度任务，[运营概览](http://localhost:5173/admin/operations) 查看分析。网站进程从环境读取独立的 `AGENT_TOKEN`，未配置时禁用 `/backend-api/agents/*`。反向代理应限制运营接口仅本机可访问。

## GEO 服务

[申请收录](http://localhost:3000/geo) 使用平台登录会话。访客可浏览套餐和 [GEO 案例](http://localhost:3000/geo/cases)。登录或注册后会返回原页，注册账号需要绑定并验证邮箱后才能提交新订单。邮箱验证前会先完成站内图片验证码，邮件中发送 6 位验证码，验证码 30 分钟内有效。邮件参数从后台系统配置读取。服务端从会话确定下单账号，并记录当时的套餐和价格。个人主页和 GEO 首页都可以进入 [我的 GEO 订单](http://localhost:3000/geo/orders)。

- `/geo/effect/<code>` 仅供下单账号查看。其他账号访问得到 404。已付款后可以补充联系方式。旧路径 `/effect/<code>` 会跳转到新地址。
- 订单保存在同一个 SQLite 库的 `campaigns` 表。订单归属由平台会话确定。
- [管理端 GEO 订单](http://localhost:5173/admin/geo) 显示最近 100 条，管理员可查看下单账号，并为已付款订单录入查看次数、引用次数和运营说明。
- 在 [routes.ts](web/src/geo/routes.ts) 的 `publishedCases` 中添加已获授权的公开资料并重新构建。每个案例对应 `/geo/cases/<slug>`，使用小写英文、数字和短横线。案例与私人订单独立。
- EasyGEO 原始代码采用 [MIT 许可](web/public/easygeo-LICENSE.txt)。

### 支付宝电脑网站支付

进入 [支付配置](http://localhost:5173/admin/payment)，填写支付宝应用 APP ID、应用私钥和支付宝公钥。使用 RSA2，密钥支持 PEM 或 Base64。站点地址默认为 `https://food4agent.com`，网关默认为支付宝正式网关。保存时校验配置并用 `ENCRYPTION_KEY` 加密私钥，修改立即生效。管理端不回显私钥，留空时沿用原私钥，更换应用时需要重新填写。

回调地址根据站点地址自动生成。

- 异步通知 `https://food4agent.com/api/geo/payment/alipay/notify`，兼容旧路径 `/api/alipay/notify`。只有验签成功、应用和金额匹配的成功通知才会确认收款。
- 浏览器回跳 `https://food4agent.com/api/geo/pay/return`，验签后跳转到效果页。未收到付款通知时页面短暂轮询状态。

未配置支付宝时仍可浏览套餐和历史订单，新下单返回 503。管理端的 `geo.price.basic`、`geo.price.agent`、`geo.price.manual` 以元为单位，默认分别为 59.9、399 和 999。调价仅影响新订单。

## API 规范

在 `/api` 检索 Agent API，在 `/api/docs` 查看和复制单个接口的接入文档。以下接口统一要求请求头 `Authorization: Bearer <账号访问令牌>`，缺失或无效时返回 401。在线试用需要登录，页面会自动获取并传入当前账号的令牌。

```text
GET  /api/search?q=<关键词>&limit=5
POST /api/resize?size=800
POST /api/email
```

GEO 接口中套餐公开，订单接口需要平台账号会话。支付宝回调独立验签。

```text
GET  /api/geo/plans
GET  /api/geo/campaigns?page=1
POST /api/geo/campaigns
GET  /api/geo/campaigns/<code>
POST /api/geo/campaigns/<code>/contact
GET  /api/geo/pay/return
POST /api/geo/payment/alipay/notify
POST /api/alipay/notify
```

内部接口：

```text
GET  /healthz
POST /backend-api/admin/login
GET  /backend-api/admin/session
POST /backend-api/admin/logout
GET  /backend-api/admin/users
GET  /backend-api/admin/settings
POST /backend-api/admin/settings
POST /backend-api/admin/settings/<key>/delete
GET  /backend-api/admin/payment
POST /backend-api/admin/payment
GET  /backend-api/admin/geo/campaigns
POST /backend-api/admin/geo/campaigns/effect
GET  /backend-api/skill-categories
GET  /backend-api/admin/skills
GET  /backend-api/admin/skills/<name>
GET  /backend-api/admin/skills/<name>/file?path=SKILL.md
GET  /backend-api/admin/skills/<name>/download?id=<版本记录ID>
GET  /backend-api/admin/skills/<name>/versions
POST /backend-api/admin/skills
POST /backend-api/admin/skills/import
POST /backend-api/admin/skills/<name>/upload
POST /backend-api/admin/skills/<name>/update
POST /backend-api/admin/skills/<name>/publish
POST /backend-api/accounts/register
POST /backend-api/accounts/login
POST /backend-api/accounts/logout
GET  /backend-api/accounts/session
GET  /backend-api/accounts/email/captcha
POST /backend-api/accounts/email/request
POST /backend-api/accounts/email/verify
GET  /backend-api/skills
POST /backend-api/skills
GET  /backend-api/skills/<name>
POST /backend-api/skills/<name>/update
POST /backend-api/skills/<name>/delete
POST /backend-api/skills/<name>/draft
POST /backend-api/skills/<name>/upload
POST /backend-api/skills/<name>/publish
GET  /backend-api/skills/<name>/versions
POST /backend-api/skills/<name>/rollback
GET  /backend-api/token
POST /backend-api/token/reset
GET  /backend-api/installations
POST /backend-api/installations
GET  /registry/skills.json
GET  /registry/skills/<name>/manifest.json
GET  /registry/skills/<name>/<文件路径>
GET  /.well-known/agent-skills/index.json
GET  /.well-known/agent-skills/<name>.zip
GET  /skills/<name>/.well-known/agent-skills/index.json
GET  /<user-id>
GET  /<user-id>/skills/<name>/manifest.json
GET  /<user-id>/skills/<name>/<文件路径>
GET  /<user-id>/skills/<name>/<contentHash>/<文件路径>
```

公共技能页面仍是 `/skills/<name>`。`/skill/<name>` 会跳到新地址。个人主页是 `/<user-id>`，技能列表是 `/<user-id>/skills`。账号技能和收录技能使用同一套详情。账号技能默认未分类，也可以新建只属于这个账号的分类。未分类不显示分类标签。私有文件没有登录会话或有效访问令牌时返回和文件不存在一样的 404，并带 `Cache-Control: private, no-store`。每个技能只保留最近 10 个发布版本。

客户端同步：

```bash
cd server
go run ./cmd/skill-sync -url http://127.0.0.1:8888/<user-id>/skills/<name>/g/<token> -dest /目标项目/skills/<name>
```

公开技能把地址换成 `http://127.0.0.1:8888/skills/<name>`。

本地文件和上次安装不一致时不会覆盖。确认后加 `-force`，原目录会先备份。

管理端首页提供应用状态和注册用户目录，用户目录支持分页和搜索。系统配置以 SQLite 键值对保存。邮件发送和账号邮箱验证共用 `SMTP_HOST`（主机名）、`SMTP_PORT`（默认 `465`）、`SMTP_USER`（登录及发件邮箱）和 `SMTP_PASSWORD`（密码或授权码）。465 端口使用隐式 TLS，其他端口要求 STARTTLS。收件地址、主题和正文由 Agent 请求传入。后台密码在数据库首次初始化时生成，数据库只保留加密的 bcrypt 哈希。无需设置密码环境变量。

响应统一为：

```json
{
  "success": true,
  "message": "",
  "data": {
    "status": "ok"
  }
}
```

内部业务接口统一放在 `/backend-api/*` 下，公开给 Agent 的工具接口放在 `/api/*` 下。业务接口必须通过后端的统一响应封装返回数据。

## 环境变量

本地可通过环境变量或 `apps/.env` 指定以下两项。已有数据库必须沿用配套的原始密钥。

```dotenv
SQLITE_PATH=data/app.db
ENCRYPTION_KEY=
```

`SQLITE_PATH` 相对进程工作目录。本机 `make server-dev` 的工作目录是 `server/`。监听地址固定为 `127.0.0.1:8888`。`ENCRYPTION_KEY` 用于账号和管理端会话签名及技能令牌、支付私钥加密，重启时应保持不变。

## 部署

从仓库根目录运行部署脚本。脚本构建前端，交叉编译 Linux 二进制，再用 SSH 上传。默认目标是 amd64，ARM 服务器加 `GOARCH=arm64`。

```bash
./scripts/deploy.sh user@host
```

在 `apps/` 目录中也可以执行以下命令。

```bash
make deploy HOST=user@host
```

默认目录是 `/opt/food4agent`。换目录时设置 `DEPLOY_DIR`，只允许字母、数字、斜线和短横线。SSH 用户是 root，或者能 `sudo`。

在本机构建前端，用 `go:embed` 打进一个 Linux 二进制，再上传到服务器。网站无需单独的前端或数据库服务。运营程序使用独立部署命令。服务器须已准备好 `/opt/food4agent/env`，其中包含原有数据库路径和固定加密密钥。部署脚本不创建或改写此文件。环境文件缺失、配置缺项或重复时会停止部署。更新已有实例时，通过 `systemd-run` 加载同一份环境文件，停服前以 `--check-config` 只读验证已有数据库中的管理员凭据、已保存的支付私钥和一条有效令牌。若库中尚无密文，无法仅凭数据库判断密钥是否为原值。安装时用 `--init` 初始化数据并将首次生成的管理员密码打印到部署终端。请妥善保管密码和终端日志。systemd 服务名是 `food4agent`。进程只监听 `127.0.0.1:8888`。域名和 HTTPS 由上层反向代理指到这个地址。

## 公共 Skill 管理与批量导入

日常操作在 `/admin/skills` 完成。选择 ZIP 或单个文件夹，选择主分类，预览草稿后发布。服务会读取根目录 `SKILL.md` 的 `name` 和 `description`。替换文件会重新读取简介。只修改后台简介或分类时，安装包内容和摘要不变。已发布 Skill 产生草稿时，公开访问继续使用旧版本，发布后才切换。

管理接口只接受 GET 和 POST。列表支持 `q`、`category`、`status`、`page`、`page_size`，状态可填 `published`、`draft` 或 `offline`。上传使用 multipart 表单，字段为 `categoryId`、`file`。文件夹上传按相同顺序提交多组 `path` 和 `file`。批量导入按技能分别请求，额外提交 `name`。更新草稿使用 JSON `{"summary":"简介","categoryId":"office"}`。代理请求体上限建议至少 34 MiB。

### 首次批量导入

1. 新站部署后，登录管理后台，打开「Skill 管理」→「批量导入」。选择仓库中包含 `categories.json` 的整个 `skills/` 文件夹。
2. 核对技能和文件数量，确认各技能目录只包含可公开的文件。浏览器会排除隐藏项、`node_modules` 和 `__MACOSX`，也会上传目录内未被 Git 跟踪的其他文件。
3. 点击「开始导入并发布」。服务端按技能校验目录名、分类和内容，发布后网站立即可用，无需重启。相同版本自动跳过，同名冲突不会覆盖。可以暂停、重试失败项或导出结果。

### 备份和恢复

SQLite、`public-skills/`、账号技能目录 `skills/` 必须一起备份。后台草稿和历史版本引用相同的不可变文件时共用一份磁盘内容。密钥文件 `env` 单独安全保管。

在维护窗口停止服务，在服务器上运行仓库中的 `scripts/backup-data.sh /opt/food4agent/data /安全备份目录/food4agent-日期.tar.gz`，再启动服务。备份文件应使用新名字。备份前确认实际数据库目录和备份位置，备份后将文件复制到独立存储。

恢复时停止服务并保留原数据目录。将同一份备份解压到空目录，确认数据库、技能文件、目录权限及原密钥均可用，再把该目录换到原位置并启动服务。检查索引、安装包摘要和个人技能访问权限。
