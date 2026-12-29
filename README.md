# food4agent

为 Agent 提供技能、Agent API 和 Wiki 知识库。技能安装地址是 `https://food4agent.com/skills/<name>`。长期规则见 `DECISION.md`。

## 安装

把 `https://food4agent.com/skills/<name>` 发给 Agent。技能会装到当前项目的 `skills/<name>`。不要装到用户主目录。同名目录已经存在时，先删掉再装。

## 静态分发

站点构建时把每个技能原样发布到 `https://food4agent.com/registry/skills/<name>/`，不压缩。索引是 `https://food4agent.com/registry/skills.json`，单个技能的文件清单是 `registry/skills/<name>/manifest.json`。版本是目录内容哈希，内容变了版本就变。

## 授权

免费 skill 用来安装和传播。Rainforest 这类付费接口不向用户要 key，也不把 key 放进仓库。

用户只在 https://food4agent.com/authorize 登录一次。food4agent 保管供应商 key，按调用计费。付费 skill 共用 `~/.food4agent/credentials.json` 里的 `access_token`，请求发到 `https://api.food4agent.com`。平台内部管理接口使用 `/backend-api/*`。公开给 Agent 的免费工具接口使用 `/api/*`，包括公共技能检索、图片缩放和邮件草稿。

`get-amazon-image` 调用 `POST /v1/rainforest/product-images`。请求体是 `asin` 加 `amazon_domain`，或 Amazon 商品页 `url`。平台用自己的 Rainforest key 取回图片地址，skill 再把图片保存到本地。

## 链接

- Skill：`https://food4agent.com/skills/hello-world`
- Skill：`https://food4agent.com/skills/terln-image-gen`
- Skill：`https://food4agent.com/skills/get-amazon-image`
- Skill：`https://food4agent.com/skills/print-fission`
- Skill：`https://food4agent.com/skills/listing`
- [Wiki](https://food4agent.com/wiki)
- 仓库：`https://github.com/xiaolinbenben/food4agent`

## 现有内容

- `skills/hello-world`：运行 `scripts/hello.py`，输出 `hello world`。
- `skills/terln-image-gen`：用 `gpt-image-2` 生成或编辑图片。
- `skills/get-amazon-image`：通过 food4agent 获取 Amazon 商品图，并保存到本地。
- `skills/print-fission`：先读取印花的共同元素，再改写风格与细节，逐张裂变。
- `skills/listing`：读取任务目录 `input/` 的商品资料，按脚本里的列生成 `output/listing.xlsx`。列还是演示列。
- Agent API：`https://food4agent.com/api`，提供公共技能检索、图片缩放和邮件草稿。

## 站点

`apps/` 是全栈站点。首页提供公共技能、个人技能、Wiki 和 Agent API 介绍。管理端 `/admin/` 提供注册用户目录和 SQLite 键值系统配置。用法见 `apps/README.md`。

