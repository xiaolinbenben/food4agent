export type Envelope<T> = {
  success: boolean;
  message: string;
  data: T;
};

export type Plan = {
  code: string;
  name: string;
  description: string;
  price_text: string;
  amount_cents: number;
};

export type Campaign = {
  public_code: string;
  product_url: string;
  product_name: string;
  industry: string;
  market: string;
  market_text: string;
  supplement: string;
  contact_type: string;
  contact_value: string;
  contact_text: string;
  plan: string;
  plan_name: string;
  amount_text: string;
  status: string;
  status_text: string;
  ai_view_count: number;
  ai_citation_count: number;
  effect_note: string;
  effect_path: string;
  created_at: string;
  updated_at: string;
};

export type CreateCampaignInput = {
  wiki_consent: boolean;
  product_url: string;
  product_name: string;
  industry: string;
  market: string;
  supplement: string;
  plan: string;
  expected_cents: number;
  expected_user: string;
};

export type UpdateCampaignDetailsInput = {
  product_name: string;
  industry: string;
  market: string;
  supplement: string;
};

type Order = Pick<Campaign, "public_code" | "product_name" | "product_url" | "plan_name" | "amount_text" |
  "status" | "status_text" | "ai_view_count" | "ai_citation_count" | "effect_path" | "created_at">;

export type OrderPage = { campaigns: Order[]; page: number; has_more: boolean };

export function fetchOrders(page: number) {
  return request<OrderPage>(`/api/geo/campaigns?page=${page}`);
}

export function loginHref() {
  return `/login?next=${encodeURIComponent(window.location.pathname + window.location.search)}`;
}

async function request<T>(path: string, init?: RequestInit): Promise<Envelope<T>> {
  const response = await fetch(path, init);
  if (response.status === 401) {
    window.location.replace(loginHref());
    throw new Error("登录已过期，请重新登录");
  }
  const payload = (await response.json()) as Envelope<T>;
  if (!response.ok || !payload.success) {
    throw new Error(payload.message || "请求失败");
  }
  return payload;
}

export function fetchPlans(): Promise<Envelope<{ plans: Plan[] }>> {
  return request("/api/geo/plans");
}

export function createCampaign(input: CreateCampaignInput): Promise<Envelope<{ public_code: string; effect_path: string; pay_url: string }>> {
  return request("/api/geo/campaigns", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(input),
  });
}

export function fetchCampaign(code: string): Promise<Envelope<Campaign>> {
  return request(`/api/geo/campaigns/${code}`);
}

export function saveContact(code: string, contactType: string, contactValue: string): Promise<Envelope<Campaign>> {
  return request(`/api/geo/campaigns/${code}/contact`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ contact_type: contactType, contact_value: contactValue }),
  });
}

export function saveCampaignDetails(code: string, input: UpdateCampaignDetailsInput): Promise<Envelope<Campaign>> {
  return request(`/api/geo/campaigns/${code}/details`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(input),
  });
}
