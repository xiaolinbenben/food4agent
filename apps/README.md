# food4agent apps

全栈站点，架构与 [fullstack-app-template](https://github.com/xiaolinbenben/fullstack-app-template) 相同。命令在 `apps/` 目录里执行。

公共首页提供公共技能、个人技能、Wiki 和 Agent API 介绍。管理端使用 `admin` / `admin123` 登录，不在公共页面展示。

本地地址：

- 公共前端：<http://localhost:3000/>
- 管理端：<http://localhost:5173/admin/>
- Go 服务：<http://localhost:8888/>

## 技术栈

- 公共前端：React + Vite + TypeScript + Tailwind CSS v4 + BoldKit
- 管理端：React + Vite + Ant Design + `@ant-design/pro-components`
- 后端：Go + Gin + GORM + SQLite
- 账号控制台在公共前端，组件沿用 neobrutalism：粗边框、硬阴影、按下位移
- 部署：一个 Linux 二进制，SSH 上传后由 systemd 启动

开发时前后端分开运行。部署时 `go:embed` 把两套前端打进同一个二进制。数据库是进程旁边的 SQLite 文件。

## 项目结构

```text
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
deploy/                 # 环境变量模板和 SSH 部署脚本
```

## 本地开发

安装依赖（需要 pnpm 11）：

```bash
corepack enable
make install
```

启动 Go 服务。不需要数据库服务。未设置 `SQLITE_PATH` 时，库文件是 `server/data/app.db`。

```bash
make server-dev
```

在另外两个终端启动前端：

```bash
make web-dev
make admin-dev
```

技能分类清单在 `../skills/categories.json`，每项包含 `id`、`label` 和技能名称数组 `skills`。修改分类后重新启动前端开发服务。公共前端构建时检查完整性，分类校验测试在 `web/` 下执行 `pnpm test`。

开发地址：

- 公共前端：`http://localhost:3000/`
- 管理端：`http://localhost:5173/admin/`
- Go 服务：`http://127.0.0.1:8888/`
- 健康检查：`http://localhost:8888/healthz`

两个 Vite 开发服务器都会将 `/backend-api`、公开 `/api` 和 `/healthz` 通过同源代理转发到 `http://127.0.0.1:8888`，因此本地开发不需要给 Gin 添加 CORS 白名单，也不需要额外的前端 `.env` 文件。启动 Go 服务后，再分别运行 `make web-dev` 和 `make admin-dev` 即可。

## Wiki 内容维护

在 `web/wiki/index.html` 维护 [Wiki 首页](http://localhost:3000/wiki) 的特色条目、热门条目和申请收录链接。热门条目按编辑顺序展示。

新增文章时，参考 `web/wiki/install-public-skills/index.html`，创建 `web/wiki/<slug>/index.html`，填写标题、摘要、正文和对应的 canonical 地址。在 Wiki 首页添加指向 `/wiki/<slug>` 的链接，例如 [安装公共技能](http://localhost:3000/wiki/install-public-skills)。构建时会自动发现文章目录。若开发服务已启动，新增目录后重启即可预览。

## API 规范

公开 Agent API：

```text
GET  /api/openapi.json
GET  /api/search?q=<关键词>&limit=5
POST /api/resize?size=800
POST /api/email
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
DELETE /backend-api/admin/settings/<key>
POST /backend-api/accounts/register
POST /backend-api/accounts/login
POST /backend-api/accounts/logout
GET  /backend-api/accounts/session
GET  /backend-api/skills
POST /backend-api/skills
GET  /backend-api/skills/<name>
PATCH /backend-api/skills/<name>
DELETE /backend-api/skills/<name>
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

管理端首页提供应用状态和注册用户目录，用户目录支持分页和搜索。系统配置以 SQLite 键值对保存。邮件发送只保存 SMTP 地址、用户名、密码和发件地址，收件地址、主题和正文由 Agent 请求传入。管理端的账号和密码写死为 `admin` / `admin123`，不在公共页面展示，也不能在页面里修改。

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

模板是 `deploy/.env.example`。本地可以复制为 `deploy/.env`，`make server-dev` 会读取它。文件不存在时使用默认值。

```dotenv
SQLITE_PATH=data/app.db
ENCRYPTION_KEY=replace-with-a-long-random-key
```

`SQLITE_PATH` 相对进程工作目录。本机 `make server-dev` 的工作目录是 `server/`。监听地址固定为 `127.0.0.1:8888`。`ENCRYPTION_KEY` 用来给管理端会话签名。

## 部署

在 `apps/` 目录执行。脚本会构建前端，交叉编译 Linux 二进制，再用 SSH 上传。默认目标是 amd64，ARM 服务器加 `GOARCH=arm64`。

```bash
make deploy HOST=user@host
```

等价命令：

```bash
deploy/deploy.sh user@host
```

默认目录是 `/opt/food4agent`。换目录时设置 `DEPLOY_DIR`，只允许字母、数字、斜线和短横线。SSH 用户是 root，或者能 `sudo`。

在本机构建前端，用 `go:embed` 打进一个 Linux 二进制，再上传到服务器。服务器上只有这一个进程，没有单独的前端或数据库服务。第一次部署会生成 `/opt/food4agent/env` 和空的 SQLite 文件，之后更新只替换二进制，不覆盖数据库和 `env`。systemd 服务名是 `food4agent`。进程只监听 `127.0.0.1:8888`。域名和 HTTPS 由上层反向代理指到这个地址。
