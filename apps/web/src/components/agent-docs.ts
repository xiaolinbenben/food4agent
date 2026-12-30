import { siteOrigin } from "@/catalog";

const authHeader = "Authorization: Bearer $FOOD4AGENT_TOKEN";
const authInfo = "在「我的主页 → 令牌」获取账号访问令牌，将其保存为环境变量 FOOD4AGENT_TOKEN。每次请求都要携带以下请求头。令牌也能读取私有技能，请勿公开。";
const responseInfo = "响应为 JSON。成功时 HTTP 200，success 为 true，读取 data。失败时 success 为 false，读取 message。HTTP 401 表示令牌缺失、无效或已重置。";

export const endpoints = [
  {
    id: "search",
    title: "信息检索",
    method: "GET",
    summary: "按名称和简介搜索公共技能，返回匹配总数和安装地址。",
    params: [
      ["q", "必填，查询字符串，1–100 个字符。多个关键词用空格分隔，全部匹配，忽略大小写。"],
      ["limit", "可选，查询参数，整数 1–20。默认返回最多 5 条。"],
    ],
    example: `curl -G '${siteOrigin}/api/search' \\
  -H "${authHeader}" \\
  --data-urlencode 'q=hello-world' --data 'limit=5'`,
    result: "data.total 是匹配总数。data.items 是结果数组，每项包含 name（技能名）、summary（简介）和 url（安装地址）。无匹配时返回空数组。",
    errors: "400 查询参数有误。503 公共技能索引暂不可用。",
  },
  {
    id: "resize",
    title: "图片处理",
    method: "POST",
    summary: "按比例缩放 PNG 或 JPEG 图片，返回 PNG 格式的 Base64 数据。小图不会放大。",
    params: [
      ["请求体", "必填，直接发送 PNG 或 JPEG 二进制文件，Content-Type 为 image/png 或 image/jpeg。最大 5 MiB、1200 万像素，单边最多 16384 像素。"],
      ["size", "可选，查询参数，最长边的像素上限。整数 1–1600，默认 800。"],
    ],
    example: `curl '${siteOrigin}/api/resize?size=800' \\
  -H "${authHeader}" \\
  -H 'Content-Type: image/jpeg' --data-binary @image.jpg`,
    result: "data.width 和 data.height 是输出宽高（像素）。将 data.png_base64 按 Base64 解码后保存为 PNG 文件。",
    errors: "400 尺寸或图片格式有误。413 文件大小或像素超限。429 服务繁忙，请稍后重试。500 图片编码失败。",
  },
  {
    id: "email",
    title: "邮件草稿",
    method: "POST",
    summary: "生成邮件草稿和 mailto 链接，默认不发送邮件。",
    params: [
      ["请求体", "Content-Type 为 application/json，最多 32 KiB，仅接受以下字段。"],
      ["to", "必填，字符串，单个收件人邮箱地址。"],
      ["subject", "必填，非空单行字符串，最多 120 个字符。"],
      ["body", "必填，非空正文字符串，最多 2000 个字符。"],
      ["send", "可选，布尔值，默认 false。仅在明确设为 true 且站点已配置 SMTP 时才尝试发送。"],
    ],
    example: `curl '${siteOrigin}/api/email' \\
  -H "${authHeader}" \\
  -H 'Content-Type: application/json' \\
  -d '{"to":"you@example.com","subject":"你好","body":"邮件正文","send":false}'`,
    result: "草稿返回 data.sent=false 和 data.mailto，可用邮件客户端打开。邮件服务器确认接收后返回 data.sent=true。",
    errors: "400 请求格式或字段有误。502 邮件服务器未确认接收。503 无法读取配置或未配置投递。",
  },
] as const;

export type Endpoint = typeof endpoints[number];

export function docSections(api: Endpoint) {
  return [
    { title: "身份验证", text: authInfo, code: authHeader, language: "text" },
    { title: "请求参数", params: api.params },
    { title: "请求示例", code: api.example, language: "bash" },
    { title: "返回结果", text: api.result },
    { title: "响应与错误", text: `${responseInfo} ${api.errors}` },
  ];
}

export function copyDocument(api: Endpoint) {
  const sections = docSections(api).map(({ title, text, code, language, params }) => [
    `## ${title}`,
    text,
    params?.map(([name, detail]) => `- \`${name}\` ${detail}`).join("\n"),
    code && `\`\`\`${language}\n${code}\n\`\`\``,
  ].filter(Boolean).join("\n\n"));
  return navigator.clipboard.writeText([
    `# ${api.title} · food4agent API`,
    `${api.method} ${siteOrigin}/api/${api.id}`,
    api.summary,
    ...sections,
  ].join("\n\n"));
}
