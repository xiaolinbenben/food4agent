export type SkillZipMeta = {
  id: string;
  displayName: string;
  description: string;
};

// 只读取 SKILL.md，用来预填新建表单。文件内容仍由服务端解析。
export async function readSkillZip(file: File): Promise<SkillZipMeta> {
  const found = await readSkillMarkdown(new Uint8Array(await file.arrayBuffer()));
  if (!found) throw new Error("压缩包里没有 SKILL.md");
  const name = frontmatterValue(found.markdown, "name");
  const id = skillId(name, found.folder);
  if (!id) {
    throw new Error(name ? "SKILL.md 的 name 需要是 2 到 32 位小写字母、数字或短横线" : "SKILL.md 缺少可用的 name");
  }
  return {
    id,
    displayName: id,
    description: clip(frontmatterValue(found.markdown, "description"), 280),
  };
}

function frontmatterValue(markdown: string, key: string) {
  const text = markdown.replace(/\r\n/g, "\n");
  if (!text.startsWith("---\n")) return "";
  const end = text.indexOf("\n---", 4);
  if (end < 0) return "";
  const lines = text.slice(4, end).split("\n");
  const prefix = `${key}:`;
  for (let index = 0; index < lines.length; index += 1) {
    const line = lines[index];
    if (!line.startsWith(prefix)) continue;
    const value = line.slice(prefix.length).trim();
    if (value !== "|" && value !== ">") return value.replace(/^['"]|['"]$/g, "");
    const block: string[] = [];
    while (index + 1 < lines.length && /^\s/.test(lines[index + 1])) {
      index += 1;
      block.push(lines[index].trim());
    }
    return block.join(value === ">" ? " " : "\n");
  }
  return "";
}

function skillId(name: string, folder: string) {
  const raw = name.trim().toLowerCase();
  if (validSlug(raw)) return raw;
  if (name.trim()) return "";
  return validSlug(folder) ? folder : "";
}

function validSlug(value: string) {
  return value.length >= 2 && value.length <= 32 && /^[a-z0-9]+(?:-[a-z0-9]+)*$/.test(value);
}

function clip(value: string, max: number) {
  return [...value.replace(/\s+/g, " ").trim()].slice(0, max).join("");
}

async function readSkillMarkdown(bytes: Uint8Array) {
  const view = new DataView(bytes.buffer, bytes.byteOffset, bytes.byteLength);
  const offset = findEnd(view);
  if (offset < 0) throw new Error("压缩包无法读取");
  const count = view.getUint16(offset + 10, true);
  let cursor = view.getUint32(offset + 16, true);
  let nested: { markdown: string; folder: string } | null = null;
  for (let index = 0; index < count; index += 1) {
    if (cursor + 46 > bytes.length || view.getUint32(cursor, true) !== 0x02014b50) throw new Error("压缩包无法读取");
    const method = view.getUint16(cursor + 10, true);
    const size = view.getUint32(cursor + 20, true);
    const nameLength = view.getUint16(cursor + 28, true);
    const extraLength = view.getUint16(cursor + 30, true);
    const commentLength = view.getUint16(cursor + 32, true);
    const local = view.getUint32(cursor + 42, true);
    const name = decode(bytes.subarray(cursor + 46, cursor + 46 + nameLength)).replaceAll("\\", "/").replace(/^\/+/, "");
    cursor += 46 + nameLength + extraLength + commentLength;
    const skill = skillPath(name);
    if (!skill) continue;
    const start = localData(view, local);
    const body = method === 0 ? bytes.subarray(start, start + size) : method === 8 ? await inflate(bytes.subarray(start, start + size)) : null;
    if (!body) throw new Error("压缩包无法读取");
    const found = { markdown: decode(body), folder: skill.folder };
    if (!skill.folder) return found;
    if (nested) return null;
    nested = found;
  }
  return nested;
}

function skillPath(name: string) {
  if (!name || name.split("/").some((part) => part === "__MACOSX" || part === ".DS_Store")) return null;
  if (name === "SKILL.md") return { folder: "" };
  const slash = name.indexOf("/");
  if (slash > 0 && name.slice(slash + 1) === "SKILL.md") return { folder: name.slice(0, slash) };
  return null;
}

function findEnd(view: DataView) {
  const start = Math.max(0, view.byteLength - 22 - 65535);
  for (let offset = view.byteLength - 22; offset >= start; offset -= 1) {
    if (view.getUint32(offset, true) === 0x06054b50) return offset;
  }
  return -1;
}

function localData(view: DataView, offset: number) {
  if (offset + 30 > view.byteLength || view.getUint32(offset, true) !== 0x04034b50) throw new Error("压缩包无法读取");
  return offset + 30 + view.getUint16(offset + 26, true) + view.getUint16(offset + 28, true);
}

function decode(bytes: Uint8Array) {
  return new TextDecoder().decode(bytes);
}

async function inflate(bytes: Uint8Array) {
  const stream = new DecompressionStream("deflate-raw");
  const writer = stream.writable.getWriter();
  const reader = stream.readable.getReader();
  const writing = writer.write(new Uint8Array(bytes)).then(() => writer.close());
  const chunks: Uint8Array[] = [];
  for (;;) {
    const next = await reader.read();
    if (next.done) break;
    chunks.push(next.value);
  }
  await writing;
  const out = new Uint8Array(chunks.reduce((total, chunk) => total + chunk.length, 0));
  let offset = 0;
  for (const chunk of chunks) {
    out.set(chunk, offset);
    offset += chunk.length;
  }
  return out;
}
