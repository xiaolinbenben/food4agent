# food4agent 智能运营

独立 Go 进程负责定时运营。Skill 维护公共目录，GEO 维护 Wiki，Ops 负责只读巡检和飞书通知。运营进程只通过本机 HTTP 访问网站，不读取网站数据库或管理员密码。

GEO 任务对已授权产品的公开页面执行确定性 GEO 审计，再把审计结果作为写作诊断交给模型。审计包含页面元数据、canonical、JSON-LD、正文结构、图片 alt、robots.txt 和 llms.txt。页面内容始终按不可信资料处理，稿件的 `evidence` 必须逐字出现在抓取资料中，审计分数不会被当作产品效果。

## 启用

1. 备份站点数据。用 `openssl rand -hex 32` 生成独立运营凭据。在服务器原有 `/opt/food4agent/env` 中加入 `AGENT_TOKEN`，保留原有 `ENCRYPTION_KEY` 和 `SQLITE_PATH`。
2. 从仓库根目录执行 `make -C apps deploy HOST=user@host` 更新网站。网站初始化时建表、导入三篇原有 Wiki 指南并开始下载统计。未配置运营凭据时，运营接口拒绝访问。
3. 准备 `/opt/food4agent/agents.env`。两个环境文件都应由 root 持有并仅允许所有者读取。不要把凭据写入代码或提交到仓库。

```dotenv
AGENT_TOKEN=
GITHUB_TOKEN=
LLM_BASE_URL=https://api.openai.com/v1
LLM_MODEL=
LLM_API_KEY=
SEARCH_TOKEN=
SITE_ORIGIN=https://food4agent.com
FEISHU_WEBHOOK=
FEISHU_SECRET=
BACKUP_DIR=/var/backups/food4agent
```

- 两份文件的 `AGENT_TOKEN` 一致。不要将网站的加密密钥或数据库路径复制到运营配置。
- GitHub 使用能调用 Code Search 的只读令牌。模型使用 Chat Completions 接口，填写接口根地址、模型名和密钥。模型会接收待审查的 GitHub 公开文件、已授权产品的公开资料、自站文章及汇总数据。
- `SEARCH_TOKEN` 使用专用空账号的访问令牌，只用于巡检站点公开搜索 API。站点令牌同时具有所属账号的私有技能读取权限，请勿使用包含私有资料的账号。
- 飞书使用自定义机器人 Webhook，开启签名校验时填写 `FEISHU_SECRET`。设置关键词时允许 food4agent。
- Ops 读取备份目录条目及文件元数据。systemd 采用动态用户，需允许列目录和读取元数据，无需开放压缩包内容。检查标准为最近七天存在非空的 .tar.gz 文件，恢复演练仍需单独执行。

4. 从仓库根目录运行 `make -C apps deploy-agents HOST=user@host`。安装前会检查配置项和网站认证，启动后补跑当天已到时间的任务。**启动后会自动公开发布内容、调用计费模型并向所配置的飞书群发送消息。** 如需分步启用，可在启动前进入 `/admin/jobs` 暂停相应任务。
5. 使用 `systemctl status food4agent-agents` 和 `journalctl -u food4agent-agents` 查看服务状态。紧急停止执行 `systemctl stop food4agent-agents`，不影响网站。

## 日常操作

| 北京时间 | 任务 |
|---|---|
| 每 5 分钟 | 首页、健康和任务巡检。每 15 分钟检查 Wiki、搜索和安装包 |
| 02:00 | 搜索 GitHub，轮询最多 40 个原始来源，每天新增最多 20 个 Skill |
| 04:00 | 检查已付款且授权公开的有效订单，维护自站文章 |
| 06:00 | 检查连续 60 个完整统计日零下载的 Skill，每日最多自动下架 5 个 |
| 08:00 | 磁盘、HTTPS 证书和备份检查 |
| 09:00 | 发送此前一个完整自然日的运营报告 |
| 周一 09:30 | 发送最近一周的运营数据与模型分析 |

- `/admin/jobs` 查看执行日志、运行耗时、模型、规则摘要及用量。手动执行最长约一分钟被领取，暂停影响后续调度。任务执行超时为 25 分钟，巡检为 4 分钟。
- `/admin/operations` 查看下载走势、访问和复制、来源、Wiki 数据。公开 ZIP 成功请求按客户端 IP、User-Agent 和技能在进程内一分钟去重。代理需正确传递访客地址，ZIP 访问应回源。下载次数包括客户端检查更新时的下载。
- `/admin/skills` 可保护、下架或恢复。下架后原链接返回 404。初次统计、恢复、统计心跳中断超过十分钟或下载计数写入失败时重新观察。自动下架跳过有草稿和受保护的条目。
- `/admin/wiki` 查看自站或订单文章的历史版本、修改原因和来源，可登记已核验的公开引用凭证。爬虫按 User-Agent 识别。订单效果由运营人员依据实测数据单独录入。
- 采集仅接受 MIT、Apache-2.0、BSD-2-Clause、BSD-3-Clause 的公开非派生仓库。检查固定提交的 ZIP，保留根目录 LICENSE、NOTICE。自动评估限 20 MiB 压缩包及 48 KiB 待审文本，格式不支持、内容风险或许可不明时跳过。静态规则和模型都不能保证第三方内容绝对安全。
- 编辑各目录的 `RULES.md` 后重新部署运营程序。模型判断不改变网站的权限、发布配额或下架标准。

## 本地验证

在仓库根目录执行 `make -C apps test agents-build`。测试使用临时数据库和模拟的外部服务。开发环境配置完成后，先启动本地网站，再在已导出运营环境变量的终端运行 `apps/agents/bin/agents --check-config`，只检查配置及本机网站连接。移除该选项会实际运行任务，需使用隔离的站点和通知渠道。
