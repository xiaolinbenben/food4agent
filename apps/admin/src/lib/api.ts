export type Envelope<T> = {
  success: boolean;
  message: string;
  data: T;
};

async function request<T>(path: string, init?: RequestInit): Promise<Envelope<T>> {
  const response = await fetch(path === "/healthz" ? path : `/backend-api${path}`, { ...init, credentials: "same-origin" });
  const body = await response.text();
  let payload: Envelope<T> | null = null;
  if (body.trim()) {
    try {
      payload = JSON.parse(body) as Envelope<T>;
    } catch {
      payload = null;
    }
  }
  if (!response.ok || !payload || !payload.success) {
    const message = payload?.message || (response.status >= 500 ? "后台服务暂时不可用，请确认 Go 服务已启动" : "请求失败");
    const error = new Error(message) as Error & { status: number };
    error.status = response.status;
    throw error;
  }
  return payload;
}

export type AdminUser = {
  id: number;
  user_id: string;
  nickname: string;
  email: string;
  created_at: string;
  updated_at: string;
};

export type SystemSetting = {
  id: number;
  key: string;
  value: string;
  description: string;
  is_secret: boolean;
  created_at: string;
  updated_at: string;
};

export function fetchHealth(): Promise<Envelope<{ status: string }>> {
  return request("/healthz");
}

export function fetchSession(): Promise<Envelope<{ username: string }>> {
  return request("/admin/session");
}

export function login(username: string, password: string): Promise<Envelope<{ username: string }>> {
  return request("/admin/login", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ username, password }),
  });
}

export function logout(): Promise<Envelope<Record<string, never>>> {
  return request("/admin/logout", { method: "POST" });
}

export function fetchAdminUsers(params: { page: number; pageSize: number; query?: string }): Promise<Envelope<{ items: AdminUser[]; total: number; page: number; page_size: number }>> {
  const search = new URLSearchParams({ page: String(params.page), page_size: String(params.pageSize) });
  if (params.query?.trim()) search.set("q", params.query.trim());
  return request(`/admin/users?${search.toString()}`);
}

export function fetchAdminSettings(): Promise<Envelope<{ items: SystemSetting[] }>> {
  return request("/admin/settings");
}

export function saveAdminSetting(setting: Pick<SystemSetting, "key" | "value" | "description" | "is_secret">): Promise<Envelope<SystemSetting>> {
  return request("/admin/settings", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(setting),
  });
}

export function deleteAdminSetting(key: string): Promise<Envelope<Record<string, never>>> {
  return request(`/admin/settings/${encodeURIComponent(key)}`, { method: "DELETE" });
}
