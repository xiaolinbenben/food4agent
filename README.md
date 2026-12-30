<p align="center">
  <a href="https://food4agent.com"><img src="apps/web/public/food4agent-mark.svg" width="88" alt="food4agent"></a>
</p>

<h1 align="center">food4agent</h1>

<p align="center">
  <strong>AI Agent 资源平台</strong><br>
  托管和分发技能，通过 API 调用工具，从 Wiki 检索和引用知识。
</p>

<p align="center">
  <a href="https://food4agent.com/skills">公共技能</a> ·
  <a href="https://food4agent.com/login">个人主页</a> ·
  <a href="https://food4agent.com/api">Agent API</a> ·
  <a href="https://food4agent.com/wiki">Wiki</a> ·
  <a href="#本地开发与部署">本地部署</a>
</p>

food4agent 让不同的 Agent 复用同一套工作流程。你可以按任务查找技能并安装到项目中，也可以把自己的流程发布为公开或私有技能，用一个固定链接分发新版本。

仓库中的 [1,400 多个技能](skills/) 覆盖[办公协作、软件开发、电商运营等 21 个分类](skills/categories.json)。每个技能（Skill）都用 `SKILL.md` 说明何时使用、如何执行，还可以附带脚本和参考资料。

## 安装第一个技能

在目标项目中打开能联网和执行本地命令的 Agent，发送下面这段话。示例需要 Python 3，无需注册账号或克隆仓库。

```text
请把 https://food4agent.com/skills/hello-world 安装到当前项目的 skills/hello-world。
如果目录已有本地修改，先停下来告诉我。安装后运行 hello-world，原样返回输出。
```

看到 `hello world` 后，就可以去[公共技能目录](https://food4agent.com/skills)按分类或关键词查找技能。详情页可以预览文件、复制安装地址和安装命令。

| 想完成的任务 | 技能 | 可以交给 Agent 的工作 |
| --- | --- | --- |
| 整理会议记录 | [meeting-minutes](https://food4agent.com/skills/meeting-minutes) | 提取决议，列出每项行动的负责人和截止日期 |
| 审查代码 | [code-review](https://food4agent.com/skills/code-review) | 检查代码质量，指出潜在问题并给出修改建议 |
| 设计印花 | [print-fission](https://food4agent.com/skills/print-fission) | 提取参考图的共同元素，编写不同风格的印花提示词 |
| 准备商品上架表 | [listing](https://food4agent.com/skills/listing) | 读取 `input/` 中的商品资料，按演示列生成 `output/listing.xlsx` |

<details>
<summary>使用仓库自带的命令行工具安装和更新</summary>

安装 Go 1.26.1 或更高版本后，在仓库根目录运行以下命令。示例使用临时项目，避免覆盖仓库自带的同名技能。

```bash
project="$(mktemp -d)"
go -C apps/server run ./cmd/skill-sync \
  -url https://food4agent.com/skills/hello-world \
  -dest "$project/skills/hello-world"
python3 "$project/skills/hello-world/scripts/hello.py"
```

实际使用时，将 `project` 设为目标项目的绝对路径。再次同步时，[skill-sync](apps/server/cmd/skill-sync/) 会校验安装包的 SHA-256 摘要。检测到本地改动时，同步会停止。确认需要替换后，添加 `-force` 可先备份原目录再更新。

</details>

## 发布自己的技能

1. [登录](https://food4agent.com/login)后进入「我的主页 → 技能 → 新建 Skill」，在线创建或上传 ZIP。根目录需要包含 `SKILL.md`，其中的 `name` 与技能 ID 一致。
2. 选择公开或私有，编辑文件并保存草稿。保存草稿不会改变已发布的内容。
3. 点击「发布版本」，核对变更说明后选择「完成发布」。从详情页复制安装地址即可在其他项目中使用。

| 来源 | 安装地址 | 访问方式 |
| --- | --- | --- |
| 平台收录 | `https://food4agent.com/skills/<name>` | 可在公共目录搜索，无需登录 |
| 个人公开 | `https://food4agent.com/<user-id>/skills/<name>` | 通过链接分享，无需登录，不进入公共目录 |
| 个人私有 | `https://food4agent.com/<user-id>/skills/<name>/g/<token>` | 所有者登录后可浏览，客户端使用带令牌的地址安装 |

> [!WARNING]
> 私有安装链接中的令牌能读取该账号下的**全部私有技能**。请勿把链接写进公开仓库或日志。若令牌泄露，请在个人主页重置令牌，所有旧私有链接会立即失效。

平台保留最近 10 个发布版本。可以在「查看历史版本」中回滚。发布和回滚只影响后续安装，已有项目需[更新本地副本](https://food4agent.com/wiki/update-installed-skills)。

## Agent API 与技能发现

在 [Agent API 目录](https://food4agent.com/api) 搜索接口，在[接入文档](https://food4agent.com/api/docs)复制单个接口的完整说明。登录后可在线试用，页面自动携带当前账号的访问令牌。

外部调用时，请从「我的主页 → 令牌」获取访问令牌，存入环境变量 `FOOD4AGENT_TOKEN`。下面的请求会搜索 `hello-world`，返回的 `data.items[0].url` 就是安装地址。

```bash
curl -fsS -H "Authorization: Bearer $FOOD4AGENT_TOKEN" 'https://food4agent.com/api/search?q=hello-world&limit=1'
```

| 接口 | 用途 | 返回结果 |
| --- | --- | --- |
| `GET /api/search` | 按名称和简介搜索公共技能 | `data.total` 为匹配总数，`data.items` 包含名称、简介和安装地址 |
| `POST /api/resize?size=800` | 在请求体中上传 PNG 或 JPEG，将长边等比缩小至最多 800 像素 | 宽高和 Base64 编码的 PNG |
| `POST /api/email` | 提交收件人、主题和正文 | 默认返回邮件草稿和 `mailto` 链接。配置 SMTP 并显式设置 `send=true` 后才会发送 |

开发安装工具时，可通过[全站发现索引](https://food4agent.com/.well-known/agent-skills/index.json)列出公共技能。安装时读取[单个技能的发现索引](https://food4agent.com/skills/hello-world/.well-known/agent-skills/index.json)，按其中的 `url` 下载 ZIP，并用 `digest` 校验文件。需要展示分类、版本和文件大小时，使用[公共目录索引](https://food4agent.com/registry/skills.json)。

## Wiki 与内容收录

[Wiki](https://food4agent.com/wiki) 提供[安装公共技能](https://food4agent.com/wiki/install-public-skills)、[发布个人技能](https://food4agent.com/wiki/publish-personal-skills)等指南。每篇文章都有独立地址，正文直接包含在 HTML 中，Agent 无需登录或执行 JavaScript 即可检索和引用。

仓库还包含 [GEO 内容收录服务](apps/README.md#geo-服务)。用户可以提交产品链接、下单并查看自己的订单。运营人员可在后台记录 AI 查看次数、引用次数和运营说明，供下单用户查看。

## 自动运营

[智能运营程序](apps/agents/README.md) 可独立部署。Skill Agent 搜索和维护公共技能，GEO Agent 自动更新 Wiki，Ops Agent 执行巡检并发送飞书报告。管理员可以查看运营数据、保护和恢复技能、查看 Wiki 版本以及暂停任务。

## 本地开发与部署

[公共站点](apps/web/)和[管理后台](apps/admin/)使用 React、TypeScript 和 Vite。[服务端](apps/server/)使用 Go、Gin 和 SQLite。部署时，两套前端资源会嵌入同一个 Go 可执行文件。

准备 Go 1.26.1+、Node.js 22 LTS、pnpm 11、Make 和 OpenSSL。从仓库根目录安装依赖并构建前端资源，供 Go 编译时嵌入。

```bash
make -C apps install
make -C apps web-build admin-build
make -C apps server-dev
```

首次初始化时，终端会打印管理员 `admin` 的随机密码，请妥善保存。打开[本地站点](http://127.0.0.1:8888/)或[管理后台](http://127.0.0.1:8888/admin/)。开发前端时，可另开终端运行 `make -C apps web-dev` 或 `make -C apps admin-dev`。

新站的公共目录需要先导入技能。进入「Skill 管理 → 批量导入」，选择包含 `categories.json` 的 [skills/](skills/) 目录，核对文件后发布。后续可在后台上传单个 ZIP 或文件夹，预览草稿并发布，无需重启服务。

[开发与配置](apps/README.md#本地开发) · [批量导入](apps/README.md#首次批量导入) · [部署](apps/README.md#部署) · [备份和恢复](apps/README.md#备份和恢复) · [架构决策](DECISION.md)
