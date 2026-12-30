export type GeoCase = {
  slug: string;
  title: string;
  summary: string;
  period: string;
  approach: string;
  results: string;
};

// 仅收录已获授权的公开资料，用户订单和联系方式不进入案例库。
export const publishedCases: readonly GeoCase[] = [];

type GeoRoute =
  | { kind: "home" | "orders" | "cases" | "missing"; title: string }
  | { kind: "case"; title: string; item: GeoCase }
  | { kind: "effect"; title: string; code: string };

export function parseGeoRoute(pathname: string, cases = publishedCases): GeoRoute {
  const path = pathname.replace(/\/$/, "");
  if (path === "/geo") return { kind: "home", title: "EasyGEO · GEO 运营服务" };
  if (path === "/geo/orders") return { kind: "orders", title: "我的 GEO 订单" };
  if (path === "/geo/cases") return { kind: "cases", title: "GEO 案例" };
  const slug = path.match(/^\/geo\/cases\/([a-z0-9]+(?:-[a-z0-9]+)*)$/)?.[1];
  const item = slug && cases.find((entry) => entry.slug === slug);
  if (item) return { kind: "case", title: item.title, item };
  const code = path.match(/^\/geo\/effect\/([a-fA-F0-9]{16})$/)?.[1];
  if (code) return { kind: "effect", title: "GEO 效果", code: code.toLowerCase() };
  return { kind: "missing", title: "404 · 找不到此页面" };
}
